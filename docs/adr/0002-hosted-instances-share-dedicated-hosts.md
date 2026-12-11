# Hosted Instances share dedicated Hetzner Hosts, one Linux account per Owner

The **Operator** hosts every **Instance**. Owners only sign up and sign in to their providers; they never touch Docker or a shell. Sandboxes need virtualization inside the machine, and Hetzner's cloud servers don't allow that, so **Hosts** are dedicated Hetzner machines. Each Host carries 25 to 30 Instances while sandboxes stay running, until AgenticID can stop idle ones. Each Owner's AgenticID and `sbx` run under that Owner's own Linux account, so Linux itself keeps one Owner's keys and sign-ins away from the others. The Operator's website asks an Instance to issue keys, and shows each key once; keys are stored only on the Instance.

## Considered Options

- **One VM per Owner** (for example AWS m7i-flex, the smallest type that allows nested virtualization). This gives the strongest separation, but costs about $70 a month per Owner.
- **Instances in each Owner's own cloud account.** This keeps the Operator off the machines, but adds a cloud sign-up and billing step to onboarding.
- **One AgenticID serving every Owner.** This would mean rewriting a design built around a single **Owner** (keys, profiles, dashboard, data folder).
