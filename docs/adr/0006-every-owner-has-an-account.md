# Every Owner has an Account, and the Free allowance resets only at a check-in

> Partly superseded by [ADR 0012](0012-free-has-no-run-allowance.md): Free no longer has a Run allowance and Unlimited Local is gone. Every Owner still needs an Account.

AgenticID runs on the **Owner**'s own **Machine**, yet it does not run without an **Account**, free or paid. It signs in through the browser, and each Machine gets its own token that can be revoked on its own. The Account is how **Plans** are enforced: Free has a monthly **Run allowance**, counted on the Machine and reset only by a signed reset that a **Check-in** brings, so Free keeps working offline until the allowance runs out; unlimited Plans must check in at least every 30 days. Company use needs the Business Plan (free for charities and non-profits), enforced by the license terms plus the Account; heavy or freelance use on Free is caught by the allowance rather than by checks.

## Considered Options

- **No Account for Local, one only for Cloud.** Simpler, but it leaves no way to hold Free to an allowance or to tell personal use from company use.
- **An offline grace period for Free.** Instead, Free never expires while offline; it simply stops when the allowance is used up.
- **Detecting company use.** Not reliable. The license terms and the allowance do that job.

## Consequences

- The **Portal** handles sign-up, Plans, billing and the list of Machines, but never holds **Keys**, prompts or provider sign-ins. Keys are created only on the Machine.
- The Free allowance is for the Account's month. A Machine linked anew gets what the Account's other Machines left of it, so removing a Machine and linking it again does not start a fresh allowance.
- Only release builds hold Runs to a Plan: they carry the public key that checks the signed Plan. A build from source has none and holds Runs to nothing, unless `AGID_ACCOUNT_KEYS` gives it a key for testing; a release build never reads that variable, so no one can make it trust a key of their own.
