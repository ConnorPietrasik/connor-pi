# PiG Piglets

A Piglet is a named agent you can select, share, or build into its own
executable. One lives in this repository.

`standard/` contains the PiG Standard Piglet and its selected product
Resources. Bare `pig` does not import or activate them.

## Use it

Build the binary, then start the Piglet from the project directory you want it
to work in:

```bash
make pig
./bin/pig --piglet piglets/standard/pig-standard.yaml
```

`pig piglet validate <path>` checks a Piglet file, and `pig piglet build <path>`
builds it into a standalone executable.