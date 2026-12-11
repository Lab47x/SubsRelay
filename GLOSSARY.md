# AgenticID

AgenticID is a local gateway that lets the owner's own programs use the owner's Claude Code, Codex and OpenRouter through one OpenAI-compatible API, under keys the owner issues.

## Language

### Who and what

**Owner**:
The one person who runs AgenticID with their own subscriptions and issues its **Keys**.
_Avoid_: user, admin, tenant

**Client program**:
A program of the **Owner**'s, such as an n8n workflow, that calls the API with a **Key**.
_Avoid_: client, app, consumer

**Provider**:
A service that answers requests: Claude Code or Codex (each an **Agent CLI**), or OpenRouter.
_Avoid_: backend, engine, vendor

**Agent CLI**:
A **Provider**'s own command-line program, installed and signed in by the **Owner**, that AgenticID runs unmodified for each **Run**.
_Avoid_: agent binary, wrapper

**Model id**:
The name a **Client program** asks for, such as `claude-code/opus` or `openrouter/google/gemini-2.5-pro`; its prefix picks the **Provider**.
_Avoid_: model name, engine

**Ready**:
An **Agent CLI** is ready when it is found, new enough, and signed in. Setup, the doctor and the dashboard all report the same readiness.
_Avoid_: healthy, available, detected

### Keys

**Key**:
The credential a **Client program** sends. It names one **Profile** and is shown once, when it is issued or **Rotated**.
_Avoid_: token, API token, secret

**Profile**:
A named set of rules a **Key** runs under: which **Model ids**, which **Run folders**, what tools and sandbox, and its **Limits**.
_Avoid_: role, scope, policy

**Rotation**:
Replacing a **Key** with a new one of the same name, **Profile** and lifetime; the old key stops working at once.
_Avoid_: regeneration, refresh

**Limits**:
How many **Runs** a **Key** may have going at once, and how many may start in an hour. Only a request that becomes a **Run** counts.
_Avoid_: quota, rate limit (for the setting itself)

### Runs and sessions

**Run**:
One request that passed every check and was handed to a **Provider**. A refused request is not a run.
_Avoid_: job, call, execution

**Session**:
An ongoing conversation with an **Agent CLI** that later **Turns** continue, so the agent keeps its own context.
_Avoid_: thread, chat, conversation (for the stored thing)

**Turn**:
One **Run** within a **Session**: the client's new message and the agent's reply. A **Session** runs one turn at a time.
_Avoid_: step, round, exchange

**Transcript match**:
Recognising a **Session** from the earlier messages a **Client program** resends, when it does not name the session.
_Avoid_: history matching, auto-resume

**Run folder**:
The folder an **Agent CLI** works in for a **Run**. A **Session** keeps the run folder of its first **Turn**.
_Avoid_: cwd, working directory, project

**Workspace**:
The default **Run folder** for **Profiles** that name no folders of their own.
_Avoid_: home, sandbox

**Data folder**:
Where AgenticID keeps its configuration, secrets and request log. No **Run folder** may be or contain it.
_Avoid_: config dir, AGID_HOME (in prose)

**Run policy**:
The rules that decide which **Run folder** a **Run** may use and what it may do there, from its **Key**'s **Profile**.
_Avoid_: permissions, sandbox rules

**Grant**:
What the **Run policy** allows one **Run**: its **Run folder**, tools, sandbox, files it may not read, and time limit.
_Avoid_: permissions, allowance
