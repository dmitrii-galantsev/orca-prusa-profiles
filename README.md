<img src="assets/icon.svg" width="64" height="64" alt="">

# orca-prusa-profiles

This tool converts PrusaSlicer profile bundles to an OrcaSlicer vendor directory. It reads the INI bundles of PrusaSlicer 2 and the YAML bundles of PrusaSlicer 3. It then slices a test model with the two slicers and compares the G-code.

It also updates the Bambu Lab profiles of OrcaSlicer from BambuStudio. See [Bambu Lab printers](#bambu-lab-printers).

## Use

Install [mise](https://mise.jdx.dev), Python 3 and Git. Then run:

```sh
mise run sources   # get the Prusa bundles and the OrcaSlicer profiles
mise run convert   # write the profiles into build/orca
mise run verify    # compare the two slicers
```

- `build/orca` is an OrcaSlicer checkout. Its `git diff` is the content for a pull request.
- `convert` increases the vendor version, writes the preset identifiers, and runs the OrcaSlicer profile check.
- `convert` also writes a comparison with the current OrcaSlicer profiles into `build/report`: the machine mapping, the changed values, and the setting mapping.
- `verify` uses the binaries in `PRUSA_SLICER` and `ORCA_SLICER`. It writes one comparison for each case into `build/verification`.
- `mise run verify -- -focus print` slices each process one time. `-focus filament` does the same for each filament.
- `mise run verify -- -names 'CORE One' -keep-gcode` slices only the matching presets and keeps the G-code files.
- `mise run verify -- -supports` slices with automatic supports.
- GitHub Actions runs `test`, `sources` and `convert`. Extract its `orca-prusa-profiles` artifact into the `resources` directory of OrcaSlicer.
- The page of the CI run shows the summary of the comparison. The `conversion-report` artifact has all the files.

For PrusaSlicer 3, use the vendor file and its configuration:

```sh
go run ./cmd/orca-profiles convert -config bundles/prusa-3.yaml \
  -source <PrusaSlicer>/resources/presets/prusa-research-fff/PrusaResearch/vendor.yaml \
  -profiles build/orca/resources/profiles -links build/links-3.json
```

## How the conversion works

| Stage | Package | Function |
|---|---|---|
| Read | `internal/repository/prusaini`, `prusayaml` | Resolves the inheritance and finds the compatible printers of each preset |
| Translate | `internal/service/convert` | Changes names, values and G-code with `rules.yaml` |
| Write | `internal/repository/orcatree` | Reads the existing vendor directory, and writes the new one with shared base presets |
| Compare | `internal/service/compare` | Compares the old and the new profiles, and makes the Markdown report |
| Verify | `internal/service/verify`, `internal/gcode` | Runs the two slicers and compares speed, flow, fan, acceleration and G-code blocks |

- **An unknown setting stops the conversion.** `internal/service/convert/rules.yaml` contains a rule for each setting, or the reason why OrcaSlicer cannot use it.
- **A new setting needs two lines.** Add its type to `internal/schema/prusaslicer.json`, and add a rule or a reason to `rules.yaml`.
- **Defaults are explicit.** When a bundle does not contain a setting, the converter writes the PrusaSlicer default.
- **The profiles replace the OrcaSlicer profiles without a change in the names.** A preset keeps its OrcaSlicer name when Prusa has the same product for its printers. A preset without a Prusa source stays unchanged.
- **One preset can become more than one.** This occurs when the value depends on the printer, for example the wipe distance.

The converter keeps each value. It changes a value only for a different unit or meaning, when the change gives the exact result of PrusaSlicer:

- `filament_max_volumetric_speed` includes the extrusion multiplier. OrcaSlicer applies the multiplier before this limit.
- `filament_shrink` is the remaining size, not the compensation.
- An acceleration of 0 becomes the acceleration that PrusaSlicer uses in its place.
- `wipe_distance` comes from the retraction and the travel speed, because PrusaSlicer has no such setting.
- A printer with one tool is a single extruder multi-material printer without ramming in OrcaSlicer. A color change (`M600`) is a manual filament change there. The converter adds a retraction after `M600`, because OrcaSlicer pushes the tool change retraction back after it.
- In the start G-code of a printer with one tool, `[0]` becomes `[initial_tool]` for the filament values. OrcaSlicer can start with a different filament slot.
- The recommended nozzle temperature range includes all the filaments of the material. OrcaSlicer blocks a print when a temperature is not in the range of the other filament.
- `ooze_prevention` is off for a printer with one tool, because PrusaSlicer ignores it there.
- When the slowdown for cooling is off, the two layer time limits are 0.
- `filament_flush_volume` has no OrcaSlicer setting. The filament notes contain `FLUSH_VOLUME=<volume>;`, and the tool change G-code reads this text.
- A high flow nozzle becomes the `High Flow` nozzle type. A filament for the two nozzle types has the same value two times.
- An OrcaSlicer setting without a PrusaSlicer equivalent gets the value that switches its function off or that PrusaSlicer uses internally.

## Configuration of a bundle

The converter has no vendor data in its code. A file in `bundles/` contains this data:

| Key | Function |
|---|---|
| `vendor`, `model_family` | OrcaSlicer vendor and family |
| `scope` | Excluded printer models and permitted filament vendors |
| `models` | OrcaSlicer name of each printer model |
| `preset_groups` | Words in a printer name that make a different model |
| `print_names`, `filament_names` | Rewrites for the preset names |
| `overrides` | Values and compatible printers (`added_printers`) that the bundle does not contain, with a reason |
| `patches` | Text replacements in one setting, with a reason |
| `chamber_wait` | Printers that also wait for a chamber temperature without a minimum, with a reason |
| `chamber_targets` | Chamber temperature for a material when the filament has none |
| `ignored_settings` | Settings of other slicers that PrusaSlicer ignores, with a reason |

## Known differences between the slicers

OrcaSlicer has no equal setting in these cases, or its engine works differently:

- **Cooling:** OrcaSlicer measures the layer time with acceleration. PrusaSlicer uses only the speed. Thus the slowdown and the fan speed are different on short layers.
- **Slowdown order:** PrusaSlicer can slow the infill first (`cooling_slowdown_logic = consistent_surface`). OrcaSlicer slows all features.
- **Crossing infill:** PrusaSlicer can limit the speed of patterns such as grid for each filament. OrcaSlicer prints them with the full infill speed.
- **Purge multiplier:** PrusaSlicer has a purge multiplier for each filament. OrcaSlicer purges the full volume.
- **Overhangs above soluble supports:** PrusaSlicer does not detect these overhangs. OrcaSlicer does.
- **Lift:** PrusaSlicer lifts up to 1.5 mm, and less on a short travel. OrcaSlicer always lifts to the full height. Thus the lift is `retract_lift`, 0.2 mm for a 0.4 mm nozzle. The INDX printers keep the maximum, because their tool change G-code reads it.
- **First layer of supports:** OrcaSlicer prints it with `initial_layer_infill_speed`. PrusaSlicer uses the lower first layer speed.
- **Infill above bridges:** PrusaSlicer has `over_bridge_speed`. OrcaSlicer prints this infill with the solid infill speed.
- **Fan on overhangs:** OrcaSlicer has one fan speed for overhangs and bridges. PrusaSlicer has a fan speed for each overhang angle.
- **Stuck filament detection:** PrusaSlicer adds `M591` before and after the ramming of the XL. OrcaSlicer has no such command.
- **Inner walls on overhangs:** OrcaSlicer applies an overhang speed in percent to the inner wall speed. PrusaSlicer applies it to the outer wall speed.
- **Bottom surfaces on soluble supports:** OrcaSlicer prints them with `initial_layer_infill_speed`.
- **Ironing:** OrcaSlicer uses the default acceleration. PrusaSlicer uses the acceleration of solid infill.
- **Short travels:** PrusaSlicer has a lower acceleration for a short travel to an outer wall.
- **Print time:** OrcaSlicer adds a fixed 260 s for `G29`.
- **Probe area:** OrcaSlicer adds the skirt distance to the first layer area when the skirt has no loops.
- **Prime tower:** PrusaSlicer keeps the last acceleration on the tower. OrcaSlicer uses the default acceleration.
- **Chamber:** The CORE One without INDX also waits for a chamber temperature above 35 °C without a minimum. PrusaSlicer waits only with a minimum. Prusament filaments wait as in PrusaSlicer.
- **Soluble supports:** OrcaSlicer labels the lowest interface layer as support.

## Bambu Lab printers

BambuStudio and OrcaSlicer use the same profile format, and OrcaSlicer has its own edits in the Bambu Lab profiles. Thus the tool does not convert these profiles. It makes a three-way merge.

```sh
mise run bambu-sources   # get the BambuStudio and OrcaSlicer profiles
mise run bambu-sync      # write the merged profiles into build/orca-bambu
mise run bambu-verify    # compare the two slicers, with the binaries in BAMBU_STUDIO and ORCA_SLICER
```

- `BAMBU_REF=<commit>` gets a different version of BambuStudio.
- `mise run bambu-verify -- -names H2C` slices one printer family. `-focus print` and `-focus filament` slice each process and each filament.
- `build/bambu-report` contains `summary.md`, one file for each printer, and `kept.md` with the edits of OrcaSlicer.

| Input | Content |
|---|---|
| Base | BambuStudio at the last synchronization (`base_commit`) |
| Source | BambuStudio now |
| Target | OrcaSlicer now |

- **Only BambuStudio changed a value:** the merge uses it.
- **Only OrcaSlicer changed a value:** the merge keeps it.
- **The two changed a value:** the synchronization stops until `resolutions` contains a decision with a reason.
- **An unknown setting, enumeration value or G-code placeholder stops the synchronization.** OrcaSlicer ignores these names silently.
- **The merge also compares the inherited values.** When one slicer moved a value to a parent preset, the preset keeps its correct value.
- **A preset that BambuStudio removed needs a replacement.** The replacement gets the old name in `renamed_from`.

`bundles/bambu.yaml` contains the data:

| Key | Function |
|---|---|
| `base_commit` | BambuStudio commit of the last synchronization. Change it when OrcaSlicer merges the result |
| `excluded_models` | Printers that are not included, with a reason |
| `resolutions` | The side to use for a conflict, with a reason |
| `removed_presets` | Replacement for a preset that BambuStudio removed |
| `removed_items` | Items of a list that OrcaSlicer does not have |
| `renamed_settings` | Old names that OrcaSlicer changes when it loads a profile |
| `unsupported_settings` | Settings that OrcaSlicer does not have, with a reason |
| `placeholders` | G-code variables that are not in the existing profiles |

Known differences between BambuStudio and OrcaSlicer:

- **Arc fitting:** BambuStudio switches it off for the printers whose firmware plans curves, and still writes arcs for lifts and supports. OrcaSlicer then writes a spiral lift as short lines. The estimated print time increases when a print has many lifts.
- **Overhangs:** BambuStudio has overhang speeds for each filament and a speed for walls fully in the air. OrcaSlicer uses the speeds of the process.
- **Cooling:** the two slicers slow down a short layer differently. With the same `slow_down_layer_time`, OrcaSlicer prints some walls and infill faster.
- **Flow limit:** OrcaSlicer applies the flow ratio before `filament_max_volumetric_speed`. BambuStudio does not. The difference is large only for foaming filaments, for example PLA Aero with a flow ratio of 0.6. OrcaSlicer prints it 67% faster.
- **Prime tower and purge:** the two slicers calculate different volumes, mostly for small nozzles.
- **Command line of BambuStudio:** it stops with a segmentation fault for two filaments without colors. The verification sets the colors.
- **Command line of OrcaSlicer:** it puts the prime tower outside the area of the two nozzles of the H2C, H2D and X2D. The verification sets the position.

## Development

```sh
mise run test
```

`internal/schema/prusaslicer.json` and `orcaslicer.json` contain the option types of the two slicers.
