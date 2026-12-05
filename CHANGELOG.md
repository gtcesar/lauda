# Changelog

## 0.2.0 (unreleased)

- `Text`, `Variables`, `SetValue` and `SetValues` for `.docx` and `.odt`.
- Marks split across runs are found; headers, footers, notes and text boxes are covered.

## 0.1.0 (unreleased)

- Open `.docx` and `.odt` from a path, bytes or `io.ReaderAt`; save to `io.Writer` or a file.
- Package layer: content types, relationships, manifest, safety limits.
- XML node tree that preserves the original bytes of what is not changed.
