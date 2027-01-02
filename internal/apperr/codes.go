// SPDX-License-Identifier: GPL-3.0-or-later

package apperr

// Registry lists every error code the asil CLI and its libraries emit, with its exit class
// (ExitFailed = 1 user-fixable, ExitInfra = 2 infrastructure). Success is the only exit 0.
//
// Scripts branch on the code and the exit class, so this is the single list:
// TestRegistryMatchesCallSites scans internal/ and cmd/ and fails when a call site uses an
// unregistered code, a different class, both classes, a non-literal code, or when a registered
// code is no longer used.
var Registry = map[string]int{
	// Exit 1: the user can fix it (bad name or argument, wrong state).
	"already_running":       ExitFailed,
	"checks_failed":         ExitFailed, // asil check: an invariant, golden or replay failed, or a known issue is stale
	"backend_unavailable":   ExitFailed, // --backend names one the target does not have
	"backends_differ":       ExitFailed, // asil compare found a difference beyond its tolerance
	"button_busy":           ExitFailed,
	"firmware_ended":        ExitFailed, // asil run: the firmware ended with a reason other than bye
	"halted":                ExitFailed,
	"led_incompatible":      ExitFailed, // the light cannot run the LED
	"battery_incompatible":  ExitFailed, // the light does not take the battery's form factor
	"instance_ambiguous":    ExitFailed,
	"instance_busy":         ExitFailed,
	"invalid_argument":      ExitFailed,
	"invalid_model":         ExitFailed, // a plant model file does not parse or holds an invalid value
	"invalid_name":          ExitFailed,
	"invalid_scenario":      ExitFailed,
	"no_light_model":        ExitFailed, // --plant on for a target that no light model names
	"no_suite":              ExitFailed, // asil check: the target has no suite/<target>/suite.toml
	"light_switching":       ExitFailed, // asil light while another switch is building
	"not_running":           ExitFailed,
	"host_rejected":         ExitFailed, // web port: a Host that --allow-host does not name
	"operation_not_allowed": ExitFailed, // web port: an operation for the CLI only
	"origin_rejected":       ExitFailed, // web port: a request from another site
	"paused":                ExitFailed, // a press while time stands still
	"port_claimed":          ExitFailed, // --web-port names another instance's port
	"unknown_recording":     ExitFailed,
	"repo_not_found":        ExitFailed, // set ASIL_REPO or run inside the repo
	"stopping":              ExitFailed,
	"target_mismatch":       ExitFailed,
	"unknown_channel":       ExitFailed,
	"unknown_model":         ExitFailed, // a battery or LED id without a model file
	"value_out_of_range":    ExitFailed,
	"wrong_mode":            ExitFailed,

	// Exit 2: infrastructure (build, sockets, files, internal failures).
	"build_failed":           ExitInfra,
	"control_error":          ExitInfra,
	"control_listen_failed":  ExitInfra,
	"control_unreachable":    ExitInfra,
	"firmware_start_failed":  ExitInfra,
	"identity_corrupt":       ExitInfra,
	"identity_failed":        ExitInfra,
	"internal":               ExitInfra,
	"lock_failed":            ExitInfra,
	"no_home":                ExitInfra,
	"no_free_port":           ExitInfra,
	"port_bind_failed":       ExitInfra,
	"port_in_use":            ExitInfra,
	"recordings_failed":      ExitInfra, // recordings.toml or one of its files is unusable
	"run_dir_failed":         ExitInfra,
	"run_file_failed":        ExitInfra,
	"run_file_invalid":       ExitInfra,
	"run_file_unreadable":    ExitInfra,
	"runtime_dir_unreadable": ExitInfra,
	"serve_failed":           ExitInfra,
	"socket_path_too_long":   ExitInfra,
	"spec_invalid":           ExitInfra,
	"spec_unreadable":        ExitInfra,
	"stop_timeout":           ExitInfra,
	"too_many_streams":       ExitInfra,
	"unsafe_runtime_dir":     ExitInfra,
}
