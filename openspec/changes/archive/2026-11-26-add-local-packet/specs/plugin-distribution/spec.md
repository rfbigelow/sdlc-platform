# Spec Delta

## MODIFIED Requirements

### Requirement: Skills are user-invocable under the plugin namespace
Each skill the plugin ships SHALL be invocable as `/sdlc-review:<skill-name>`. A skill that writes files outside the project's `.review/` directory SHALL be invocable only by the user, not by the model on its own initiative. A skill that writes only under `.review/` MAY be invoked by the model.

#### Scenario: init-project is listed
- **WHEN** the plugin is enabled in a session
- **THEN** `/sdlc-review:init-project` is available as a command

#### Scenario: init-project is not model-invoked
- **WHEN** the `init-project` skill definition is read
- **THEN** it disables model invocation

#### Scenario: packet is model-invocable
- **WHEN** the `packet` skill definition is read
- **THEN** it does not disable model invocation, and the only file writes it is granted are under `.review/`
