# License Header

## Guideline

- Start every new code file, including test files, with the license header below; report an existing code file that lacks it instead of adding it, unless the task covers it.
- The header comes first in the code file, followed by a blank line; only a line a tool requires at the top (a shebang, an encoding line) stays above it.
- The header text below is plaintext; when writing it into a code file, prefix every line with the file language's line-comment token and a space, and an empty line with the token alone:
  - `go`: `//`
- In a code file whose language has no line comments, wrap the header text in one block comment instead, with its opening and closing delimiters on lines of their own.
- Documentation and data formats (e.g. Markdown, JSON, YAML, TOML) don't carry the header, even where they allow comments.
<!-- Project-specific / Guideline -->

## SPDX identifier

The header for each code file is:

```
Copyright (C) 2025-2027 T-Force I/O
SPDX-License-Identifier: MIT
```

<!-- Project-specific / SPDX identifier -->

## Project-specific

<!-- Project-specific / Project-specific -->
