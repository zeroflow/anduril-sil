/* SPDX-License-Identifier: GPL-3.0-or-later */
/*
 * The plant behind a C interface, for Go (core.go) and the browser core. Models come in as the lists of
 * numbers that words.go writes; registers are numbered as there. There is no global state: plants are
 * independent of each other, and one plant belongs to one thread at a time. Times are µs of sim time.
 */
#pragma once

#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

/* the plant steps at sim times that are multiples of it, and no integration step is longer */
enum { PLANT_TICK_US = 10000 };

/* the values a plant gives, in the order they are sent: two inputs of the firmware, then debug outputs */
enum {
	PLANT_VBAT,      /* V, at the MCU */
	PLANT_TEMP,      /* C, as the MCU's sensor reads it */
	PLANT_I_LED_CMD, /* mA */
	PLANT_I_LED,     /* mA */
	PLANT_LUMENS,
	PLANT_CELL_V,
	PLANT_I_BAT,     /* mA */
	PLANT_SOC,
	PLANT_T_HEAD,
	PLANT_T_DRIVER,
	PLANT_VALUES,
	PLANT_INPUTS = PLANT_I_LED_CMD /* how many of them are inputs */
};

typedef struct plant plant;

/* plant_view is what a plant shows after a call: the time it has reached, its state, and its values, rounded. */
typedef struct {
	int64_t t;
	double soc, vrc, t_head, t_driver, t_body, t_sensor, ambient;
	double value[PLANT_VALUES]; /* as of the last boot or step */
	uint32_t changed;           /* bit i: value[i] changed since it was last sent */
} plant_view;

/* plant_new is a plant at time 0 with all registers 0, or NULL when a list is malformed. */
plant *plant_new(const double *light, int light_n, const double *cell, int cell_n, double soc, double ambient, double sensor_offset);
void plant_free(plant *);

/* plant_boot gives all values, as sent; plant_step goes to t and gives those that changed since they were sent. */
void plant_boot(plant *, plant_view *);
void plant_step(plant *, int64_t t, plant_view *);

/* plant_observe records that the firmware set a register at t, at or after the last step. */
void plant_observe(plant *, int64_t t, int reg, double v);
/* plant_restart records that the firmware restarted at t: all registers are 0. */
void plant_restart(plant *, int64_t t);

/* plant_at goes to t without sending anything: the state to carry on from. plant_resume puts that state, with the
 * values that were sent, into a new plant of the same light, whose registers are all 0. */
void plant_at(plant *, int64_t t, plant_view *);
void plant_resume(plant *, const plant_view *);

/* Changes from outside, at t or at once. plant_cell keeps the heat; it gives 0 for a malformed list. */
void plant_ambient(plant *, int64_t t, double c, plant_view *);
void plant_sensor_offset(plant *, double c);
int plant_cell(plant *, int64_t t, const double *cell, int cell_n, double soc, plant_view *);

/* plant_commanded is the current in A the driver regulates to for the registers regs, and in each[] that of
 * each channel, at most 8; -1 when the list is malformed. It needs only the first part of a light's list. */
double plant_commanded(const double *light, int light_n, const double *regs, double *each);

/* plant_cell_at gives the open-circuit voltage and the resistance of a cell; 0 when the list is malformed. */
int plant_cell_at(const double *cell, int cell_n, double soc, double *ocv_v, double *ri_ohm);

/* plant_round rounds v to the resolution of value i, half away from zero. */
double plant_round(int i, double v);

/* Single steps of the physics, for tests. */
typedef struct {
	double i_cmd, i_led, i_bat, vbat, p_in, p_led, p_body, lumens;
	int limited, uvlo;
} plant_point;

/* plant_set puts a plant into the state of the view, with these registers. */
void plant_set(plant *, const plant_view *, const double *regs);
/* plant_operate is the operating point now; plant_boost that of a dac-ranges driver for a current. */
void plant_operate(const plant *, plant_point *);
void plant_boost(const plant *, double i_cmd, plant_point *);
/* plant_advance integrates dt seconds with a given operating point. */
void plant_advance(plant *, const plant_point *, double dt, plant_view *);
double plant_sensed(const plant *);
double plant_led_vf(const plant *, double i);
double plant_led_flux(const plant *, double i);
double plant_led_flux_factor(const plant *, double t_head);
double plant_led_power(const plant *, double i);
double plant_led_current_for(const plant *, double p, double hi);
double plant_on_current(const plant *, int channel);

#ifdef __cplusplus
}
#endif
