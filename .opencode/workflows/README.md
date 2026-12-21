# Flowgraph workflows

Multi-agent development workflows for the
[Flowgraph](https://github.com/alvarolorentedev/opencode-flowgraph)
plugin for [OpenCode](https://opencode.ai). kind-ocp is developed by
running these workflows: a round objective goes in, gated increments
come out.

- `greenfield.yaml` — deliver a project in gated increments: `po`
  scopes the objective, `dev` implements one increment per pass, and
  `tester`, `concise`, `reviewer`, and `security` gate each one;
  `conductor` routes the loop.
- `single.yaml` — the same gates around exactly one roadmap item, for
  rounds that run in parallel with a longer in-flight round.
- `docs.yaml` — `writer` reworks documentation, `docs-reviewer` gates
  it on factual correctness and information density.

Start a round from OpenCode with
`/flowgraph run <workflow> "<objective>"`.

The workflows reference agent names (`po`, `dev`, `tester`, `concise`,
`reviewer`, `security`, `conductor`, `writer`, `docs-reviewer`).
Their prompts live in `.opencode/agents/` on each development
machine and are not committed; without them OpenCode resolves the
names against its global agent config instead.
