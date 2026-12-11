# PiG Piglets

A Piglet is a named agent you can select, share, or build into its own
executable. Two live in this repository.

`standard/` contains the explicit PiG Standard Piglet and its selected product
Resources. Bare Stock PiG does not import or activate them.

`pig-bolt/` is the experimental Piglet that compiles a session's TypeScript
extensions with the Pi-Bolt compiler (not an official Pi-Bolt project); see its
README. Its one-file `pig-aot.yaml` is a Piglet named `pig-aot` that extends it:
`pig --piglet piglets/pig-bolt/pig-aot.yaml` and `pig piglet build` of that path
work. It does not make the bare name `pig-aot` resolve.

## Use one

Build the binary, then start the Piglet from the project directory you want it
to work in:

```bash
make pig
./bin/pig --piglet piglets/standard/pig-standard.yaml
```

`pig piglet validate <path>` checks a Piglet file, and `pig piglet build <path>`
builds it into a standalone executable. See `docs/site/docs/piglets.md`.