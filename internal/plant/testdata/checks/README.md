# Check files of the plant

Recorded register changes of a light, and the plant's state after them. They were written by the plant's first
version, in Go, before C++ took its place (change `p14-shared-plant`), and have to be reproduced **bit by bit**:
by the plant inside `asil`, by the same code under the sanitizers, and as WebAssembly.

`LIGHT_CELL.txt` holds random register changes, with changes of the cell, the room temperature and the sensor's
error, and firmware restarts. `LIGHT_plant-*.txt` holds what the firmware did in that scenario of the light's suite.

One line each, times in µs; numbers are in their shortest form that reads back to the same bits:

| Line | Meaning |
|---|---|
| `light N ...`, `cell N ...` | the model as N numbers (`words.go`) |
| `start 0 SOC AMBIENT OFFSET` | the plant is created, and boots |
| `o T REG V` | the firmware sets a register |
| `a T C`, `f T C`, `r T` | room temperature, sensor error, firmware restart |
| `soc T SOC`, then `swap N ...` | another cell with that charge |
| `s T ...` | the state at T, after steps of 10 ms: the seven values of the state, the operating point, the values sent |
| `h HASH` | FNV-1a over the states after every step so far |

When the model of a light changes on purpose, its files no longer say anything about the new values, but still hold
for the physics: they carry their model with them. **They only change when the physics are meant to change**, and then
the new ones prove only that all users agree, not that the numbers are right; that is for the other tests.
