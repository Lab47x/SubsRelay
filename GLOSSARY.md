# AgenticID

AgenticID is a gateway that lets the owner's own programs use the owner's Claude Code, Codex, Antigravity, ChatGPT plan, local models and OpenRouter through one OpenAI-compatible API, under keys the owner issues. It runs on the owner's own machine; Cloud makes that machine reachable from anywhere. Users see the product as **SubsRelay**; AgenticID stays its name in the code and in these design documents.

## Language

### Who and what

**Owner**:
The one person who runs AgenticID with their own subscriptions and issues its **Keys**. Every Owner has an **Account**.
_Avoid_: user, admin, tenant, customer

**Client program**:
A program of the **Owner**'s, such as an n8n workflow, that calls the API with a **Key**.
_Avoid_: client, app, consumer

**Machine**:
A computer of the **Owner**'s that runs AgenticID and is linked to their **Account**. A **Cloud** Machine also has an **Address**.
_Avoid_: device, host, node, instance, laptop

**Provider**:
A service that answers requests: Claude Code, Codex or Antigravity (each an **Agent CLI**), ChatGPT through the **Owner**'s own plan, a **Local model source**, or OpenRouter.
_Avoid_: backend, engine, vendor

**Agent CLI**:
A **Provider**'s own command-line program, signed in by the **Owner**, that AgenticID runs unmodified for each **Run**.
_Avoid_: agent binary, wrapper

**Managed CLI**:
An **Agent CLI** that AgenticID installed into its own folder and keeps updated, as opposed to one the **Owner** installed.
_Avoid_: bundled CLI, embedded CLI

**Local model source**:
A model server on the **Owner**'s own **Machine** or network, such as Ollama or LM Studio, whose models AgenticID offers under a prefix the Owner picks.
_Avoid_: local provider, model backend

**Model id**:
The name a **Client program** asks for, such as `claude-code/opus`, `ollama/qwen3:8b` or `openrouter/google/gemini-2.5-pro`; its prefix picks the **Provider**.
_Avoid_: model name, engine

**Ready**:
An **Agent CLI** is ready when it is found, new enough, and signed in. Setup, the doctor and the **Dashboard** all report the same readiness.
_Avoid_: healthy, available, detected

**Dashboard**:
AgenticID's own web page on the **Machine**, never served through the **Relay**, where the **Owner** manages **Keys** and **Profiles** and reads the request log.
_Avoid_: portal, console, admin panel

### Products and plans

**Local**:
AgenticID on the **Owner**'s own **Machine**, used by **Client programs** that reach it directly: on that Machine, in its containers, or on the Owner's own network.
_Avoid_: self-hosted, on-prem, free version

**Cloud**:
The paid product that makes a **Machine** reachable from anywhere at its **Address**, through the **Relay**, with no setup on the **Owner**'s network.
_Avoid_: hosted, hybrid, remote server, fully cloud

**Operator**:
The business that runs the **Portal** and the **Relay**. The Operator never holds an **Owner**'s **Keys**, prompts or provider sign-ins.
_Avoid_: admin, provider, host

**Account**:
An **Owner**'s sign-in with the **Operator**, free or paid, which carries their **Plan** and lists their **Machines**.
_Avoid_: user, profile, login

**Plan**:
What an **Account** may do: Free, Unlimited Local, Cloud or Business. Each includes the one before it.
_Avoid_: tier, subscription (that word is for a **Provider**'s own plans), license

**Run allowance**:
How many **Runs** a Free **Plan** may start in a calendar month, counted on the **Machine**.
_Avoid_: quota, credits, limit (**Limits** belong to a **Key**)

**Check-in**:
A **Machine**'s regular contact with the **Operator**, which refreshes its **Plan**, resets its **Run allowance** and offers updates.
_Avoid_: heartbeat, sync, ping

**Portal**:
The **Operator**'s website where an **Owner** signs up, picks and pays for a **Plan**, and sees their **Machines**.
_Avoid_: dashboard, console, control panel

### Cloud

**Relay**:
The **Operator**'s server that passes encrypted traffic between **Client programs** and **Cloud** **Machines** without being able to read it.
_Avoid_: tunnel, proxy, gateway

**Address**:
The public name a **Cloud** **Machine** is reached at: a name the **Owner** picks plus four random digits, such as `abu-4821` under the cloud domain. Further Cloud Machines on the same **Account** add their own name in front, such as `studio.abu-4821`.
_Avoid_: subdomain, URL, endpoint, hostname

### Keys

**Key**:
The credential a **Client program** sends. It names one **Profile** and is shown once, when it is issued or **Rotated**.
_Avoid_: token, API token, secret

**Global key**:
A **Key** that also works through **Cloud**. Keys are local by default: they work only when a request reaches the **Machine** directly.
_Avoid_: public key, remote key, cloud key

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

**Client tool**:
A tool a **Client program** defines in its request and runs itself. When a request has client tools, the **Agent CLI**'s own tools are switched off for that **Run**.
_Avoid_: function, custom tool

**Agent mode**:
A **Run** in which the **Agent CLI** works with its own tools in the **Run folder**, because the request has no **Client tools**.
_Avoid_: autonomous mode, tool mode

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
