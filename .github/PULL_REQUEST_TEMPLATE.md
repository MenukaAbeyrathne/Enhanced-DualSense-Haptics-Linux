## Summary

Describe what this change does and why it is needed.

## Changes

- 

## Tests

List the commands you ran and their results, for example:

```bash
cd Source
go test ./...
go test -count=1 -tags usb .
go test -count=1 -tags bluetooth .
go vet ./...
python3 scripts/test_hub_integration.py /path/to/enhanced-dualsense-hub
```

## Hardware verification

State which parts were tested with a physical DualSense and BeamNG.drive, and which parts were not tested.

- Controller model and firmware:
- Connection (USB / Bluetooth):
- Linux distribution and desktop:
- Result:

## Checklist

- [ ] The change is focused and does not include unrelated edits.
- [ ] The BeamNG Lua mod is unchanged, or the protocol change is documented in `Source/docs/`.
- [ ] Documentation was updated when behaviour or setup steps changed.
- [ ] I did not add secrets, personal paths or private data.
- [ ] I did not claim hardware behaviour that I did not test.
