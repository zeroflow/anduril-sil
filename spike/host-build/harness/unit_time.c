/* Task 4.1 unit check: the time model alone, no firmware.
 * Stub vectors count deliveries; the checks drive registers the way
 * Anduril's boot code does and call the harness time points directly. */
#include <stdio.h>
#include <stdlib.h>
#include <avr/io.h>
#include <avr/interrupt.h>
#include <avr/sleep.h>
#include <util/delay_basic.h>
#include "harness.h"

void host_spin(void);
static unsigned long n_pit, n_adc, n_pcint;
void __vector_6(void)  { n_pit++; RTC.PITINTFLAGS = RTC_PI_bm; }
void __vector_8(void)  { n_pcint++; }
void __vector_26(void) { n_adc++; }

static int failures;
#define CHECK(cond, ...) do { if (cond) printf("  PASS  "); else { printf("  FAIL  "); failures++; } \
                              printf(__VA_ARGS__); printf("\n"); } while (0)

static struct switch_edge edges[] = { { SIM_MS(5000), 1 }, { SIM_MS(5100), 0 } };

static void unexpected_end(void)
{
    printf("  FAIL  reached the end of sim time (nothing woke the last sleep)\nUNIT CHECK FAILED\n");
    exit(1);
}

int main(void)
{
    struct harness_config c = { .vbat = 3.7, .temp_c = 25.0, .edges = edges, .n_edges = 2,
                                .end = SIM_MS(10000), .passes_per_event = 1,
                                .on_end = unexpected_end };
    harness_init(&c);

    /* boot as mcu_clock_speed() + mcu_wdt_active() + sei() do */
    _PROTECTED_WRITE(CLKCTRL.OSCHFCTRLA, CLKCTRL_FRQSEL_12M_gc | CLKCTRL_AUTOTUNE_bm);
    RTC.PITINTCTRL = RTC_PI_bm;
    RTC.PITCTRLA = RTC_PERIOD_CYC512_gc | RTC_PITEN_bm;
    sei();

    /* 1000 ms of _delay_loop_2 at the boot prescaler (none, 12 MHz):
     * 12e6 cycles = 3e6 counts = 3000 x 1000 counts */
    simtime_t t0 = harness_now();
    for (int i = 0; i < 3000; i++) _delay_loop_2(1000);
    double ms = (double)(harness_now() - t0) * 1000.0 / SIM_HZ;
    printf("1000 ms of _delay_loop_2 at 12 MHz, PIT CYC512: %.3f ms, %lu WDT ticks\n", ms, n_pit);
    CHECK(ms == 1000.0, "delay time is exactly 1000 ms (%.6f)", ms);
    CHECK(n_pit == 64, "PIT CYC512 @ 32.768 kHz = 15.625 ms -> 64 ticks/s (got %lu)", n_pit);

    /* prescaler: clock_div_2 halves CLK_PER, same counts take twice as long */
    _PROTECTED_WRITE(CLKCTRL.MCLKCTRLB, CLKCTRL_PDIV_2X_gc | CLKCTRL_PEN_bm);
    n_pit = 0; t0 = harness_now();
    for (int i = 0; i < 1500; i++) _delay_loop_2(1000);
    ms = (double)(harness_now() - t0) * 1000.0 / SIM_HZ;
    CHECK(ms == 1000.0 && n_pit == 64, "PDIV 2X: 1.5e6 counts = %.3f ms, %lu ticks", ms, n_pit);
    _PROTECTED_WRITE(CLKCTRL.MCLKCTRLB, 0);

    /* interrupts held while I is clear, delivered once (flag) after sei */
    cli(); n_pit = 0;
    for (int i = 0; i < 300; i++) _delay_loop_2(1000);   /* 100 ms, ~6 periods */
    CHECK(n_pit == 0, "no delivery with I clear (%lu)", n_pit);
    sei(); _delay_loop_2(1);
    CHECK(n_pit == 1, "one pending PIT delivered after sei (%lu)", n_pit);

    /* standby tick: PERIOD CYC4096 = 8 Hz */
    RTC.PITCTRLA = ((8 + 3) << 3) | RTC_PITEN_bm;
    n_pit = 0;
    for (int i = 0; i < 3000; i++) _delay_loop_2(1000);
    CHECK(n_pit == 8, "PIT CYC4096 -> 8 ticks/s (%lu)", n_pit);
    RTC.PITCTRLA = RTC_PERIOD_CYC512_gc | RTC_PITEN_bm;

    /* ADC: free-running conversions on AIN25 at 3.7 V, 1.024 V ref, ACC16 */
    VREF.ADC0REF = VREF_REFSEL_1V024_gc;
    ADC0.CTRLA = ADC_FREERUN_bm | ADC_ENABLE_bm;
    ADC0.CTRLB = ADC_SAMPNUM_ACC16_gc;
    ADC0.CTRLC = ADC_PRESC_DIV4_gc;
    ADC0.MUXPOS = ADC_MUXPOS_AIN25_gc;
    ADC0.INTCTRL = ADC_RESRDY_bm;
    ADC0.COMMAND = ADC_STCONV_bm;
    n_adc = 0;
    host_spin();                                       /* next event = ADC result */
    uint16_t raw = ADC0.RES;
    /* mcu_vdivider_raw2cooked16 with VOLTAGE_SLOPE 995, OFFSET 1 (D3AA hwdef) */
    double v = ((uint32_t)raw * 430 / 995 + 1 * 64) / 6400.0;
    printf("ADC AIN25: RES=%u -> %.3f V via the D3AA divider formula\n", raw, v);
    CHECK(n_adc == 1 && v > 3.65 && v < 3.80, "ADC result after one conversion reads ~3.7 V");
    double t_conv = harness_now_ms();
    host_spin();
    printf("        free-running conversion period %.1f us\n", (harness_now_ms() - t_conv) * 1000.0);
    ADC0.CTRLA = 0;

    /* PCINT: both-edge sense on PA4, press at 5000 ms wakes power-down sleep */
    PORTA.PIN4CTRL = PORT_PULLUPEN_bm | PORT_ISC_BOTHEDGES_gc;
    RTC.PITCTRLA = 0;                                  /* only the switch can wake us */
    set_sleep_mode(SLEEP_MODE_PWR_DOWN);
    sleep_enable();
    sleep_cpu();
    sleep_disable();
    CHECK(n_pcint == 1 && harness_now() == SIM_MS(5000) && !(VPORTA.IN & PIN4_bm),
          "press edge wakes power-down at %.3f ms, PA4 reads low", harness_now_ms());

    printf("%s (%d failures)\n", failures ? "UNIT CHECK FAILED" : "UNIT CHECK PASSED", failures);
    return failures ? 1 : 0;
}
