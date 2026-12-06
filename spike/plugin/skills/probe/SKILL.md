---
name: probe
description: Throwaway spike probe. Starts one subagent that writes a file.
allowed-tools: Agent, Write(.review/**), Edit(.review/**)
---

Start one subagent with the Agent tool: agent type `spike:prober`, `run_in_background` set to `false`, task message exactly `Write the probe file.`

When it returns, reply with one line saying what it replied, and stop.
