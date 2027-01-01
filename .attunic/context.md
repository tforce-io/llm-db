# Project Context

Part of the project memory: human-readable memory of what this project is.

The reading and writing rules for this file and the rest of `.attunic/` are defined in [attunic-protocol.md](../.agents/attunic-protocol.md). The user fills this file in, manually or by asking an agent to help; change it only on such a request and after the user explicitly confirms that change (see [attunic-protocol.md's Write Rules](../.agents/attunic-protocol.md#write-rules)).

For filled-in examples of this file, see [tf-attunic-examples](https://github.com/tforce-io/tf-attunic-examples); use them as a reference for structure and level of detail, never as a source of this project's content.

## Abstract

A newcomer should be able to tell what the software does without knowing what it is built with. Write the abstract about the domain, not the technology, as one paragraph, in simple terms:
<!-- Project-specific / Abstract -->

LLM DB is a curated source of truth about Large Language Models: their capabilities, costs, limits, modalities, and deployments across providers; kept in structured, machine-readable form. The project also ships LocalAI YAML configurations and a small CLI that exports the catalog to the formats other tools consume.

## Technical Specifications

The technical aspects of the project: what it is built with and what working on it requires.

Write one bullet per aspect, as `- <Aspect>: <value>.`, such as primary language, frameworks, architecture style, build system, test runner, linter, databases, environment prerequisites.

Write `None` as the value of an aspect the project lacks but an agent would look for, such as a build system, test runner, or linter.

<!-- Project-specific / Technical Specifications -->

- Primary language: Go.
- Data formats: JSON, YAML.
- CLI framework: `github.com/spf13/cobra`.
- Logging: `github.com/rs/zerolog`.
- Build system: `go`.
- Test runner: `go test`.
- Linter: `gofmt`.
- Supported output format: Bifrost Datasheet, OpenCode v1 Configuration.

## Layout

[project-structure.md](../.agents/project-structure.md) holds the reference layouts of this project's languages and frameworks.

List of important folders, files and their roles in the project:

Write the list as a tree in a fenced block, one entry per line with its role as a `#` comment, mirroring the actual file system.

When the list is not empty and a top-level file/folder is missing from it, prompt the user to update it.

<!-- Project-specific / Layout -->

```
├── .agents/            # project AI agent instructions (attunic-protocol, coding-conventions, development-guideline, license-header, memory-template, project-structure, pull-request-guideline)
├── .attunic/           # project AI agent memory (context, memory)
├── json/               # data in JSON format
│   ├── refs/           # snapshot models data from popular providers
│   │   ├── bifrost/         # reference models data from Bifrost
│   │   ├── kilocode/        # reference models data from KiloCode
│   │   └── opencode/        # reference models data from OpenCode
│   ├── samples/        # sample data for testing
│   ├── models.json         # project models data
│   ├── models.schema.json  # project JSON schema for models data
│   ├── providers.json      # project providers data
│   └── providers.schema.json # project JSON schema for providers data
├── yaml/               # data in YAML format
│   └── LocalAI/        # sample LocalAI deployment configurations
├── schema/             # Go types mirroring each JSON format
│   ├── llmdb/              # project models and providers format
│   ├── bifrost/            # Bifrost datasheet format
│   ├── opencode/           # OpenCode v1 config format
│   │   └── v2/             # OpenCode v2 config format
│   ├── opencode_cloud/     # OpenCode cloud API format
│   └── dotenv/         # minimal .env parser
├── engine/             # cobra wiring, CLI modules
├── common/             # shared scalar types
├── config/             # global logger setup
├── exported/           # generated exports
├── .copier-answers.yml # project Copier answers
├── .editorconfig       # EditorConfig configuration
├── .gitignore          # git ignore patterns
├── LICENSE             # MIT license text
├── README.md           # project overview
├── go.mod              # Go module definition
├── go.sum              # Go module checksums
└── main.go             # program entrypoint
```

## Layer Dependencies

List of architecture layers and their relationships:

- Declare the innermost architecture layer first.
- An architecture layer may depend only on itself and on the architecture layers in its `Depends on` column, all declared before it.
- If an architecture layer appears in the table below, the dependency graph must be enforced.

| Architecture layer | Path | Depends on | Must never contain |
|--------------------|------|------------|--------------------|
| <!-- Project-specific / Layer Dependencies --> | | | |

### Deliberate Exceptions

List of documented exceptions:

- Record each exception with its reason and the condition for fixing it.
- Only exceptions to the architecture layers above belong here.
- An undocumented exception is a defect; a documented one is allowed, and revisited once its `Revisit-if` condition holds.

| What | Why | Revisit-if |
|------|-----|------------|
| <!-- Project-specific / Deliberate Exceptions --> | | |

## Supporting Tools

Use the tools declared here over alternatives, so every development environment gets the same results.

List each required tool/library under its own heading, followed by the commands for each use case.

<!-- Project-specific / Supporting Tools -->

### Build

- `go build -o llm-db.exe .` — build the CLI from the root package (Windows).
- `go build -o llm-db .` — build the CLI from the root package (Unix).

### Test

- `go test ./...` — run the whole test suite.
- `go test -race ./...` — run the suite with the race detector; required for changes that touch concurrency (per `.agents/coding-conventions.md`).

### Lint

- `gofmt -l .` — check formatting; must report no files.
- `gofmt -w .` — apply canonical formatting.
- `go vet ./...` — go static analysis.

## Project-specific

<!-- Project-specific / Project-specific -->
