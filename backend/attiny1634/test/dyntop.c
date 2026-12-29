// SPDX-License-Identifier: GPL-3.0-or-later
/* Timer 1 as the Emisar D4v2 uses it: phase-correct PWM with TOP in ICR1 (mode
 * 10, table 12-5), and a new TOP while it counts (12.8.4). First TCNT1 at fixed
 * times, reported at the end. A new TOP is never below the counter while it counts
 * up: the firmware avoids that, too. Then the overflow interrupt toggles PORTA0,
 * with TOP 255, from the 10th on 1000, from the 20th on 4095. */
#include "test.h"
#define WAIT(n) __builtin_avr_delay_cycles(n)
#define READ() (v[i++] = TCNT1)

static volatile uint8_t n;
ISR(TIMER1_OVF_vect)
{
    PORTA ^= 1;
    if (++n == 10) ICR1 = 1000;
    if (n == 20) ICR1 = 4095;
}

int main(void)
{
    static uint16_t v[16];
    uint8_t i = 0;
    TCCR1A = 1 << WGM11;
    TCCR1B = 1 << WGM13 | 1 << CS10;
    ICR1 = 2000;
    TCNT1 = 0;
    WAIT(500); READ();                      /*  500 up */
    WAIT(1000); READ();                     /* 1500 up */
    WAIT(1000); READ();                     /* 1500 down */
    WAIT(1000); READ();                     /*  500 down */
    TCNT1 = 0; WAIT(500); READ();           /*  500 up: written while counting down */
    ICR1 = 1000; WAIT(1000); READ();        /*  500 down: lower TOP while counting up */
    WAIT(1000); READ();                     /*  500 up */
    ICR1 = 3000; WAIT(2000); READ();        /* 2500 up: higher TOP while counting up */
    WAIT(1000); READ();                     /* 2500 down */
    ICR1 = 2000; WAIT(1000); READ();        /* 1500 down: lower TOP while counting down */
    ICR1 = 4000; WAIT(1000); READ();        /*  500 down: higher TOP while counting down */
    WAIT(1000); READ();                     /*  500 up */
    WAIT(3000); READ();                     /* 3500 up */
    WAIT(1000); READ();                     /* 3500 down */
    TCCR1B = 0;
    TCCR1A = 0;
    for (uint8_t k = 0; k < i; k++) RESULT(v[k]);

    TCCR1A = 1 << WGM11;
    ICR1 = 255;
    TCNT1 = 0;
    TCCR1B = 1 << WGM13 | 1 << CS10;
    TIFR = 1 << TOV1;
    TIMSK = 1 << TOIE1;
    sei();
    for (;;) {}
}
