# Culprit architecture decision notebook

Use the [architecture guide](arcutinture.md) to follow the code. Use this notebook to explain why a design fits Culprit and when another design might work better.

Keep **documented facts** separate from **your interpretation**. Link to a requirement, code or test for each fact. If you cannot find the original reason for a choice, write “unknown” and record your own reasoning separately.

## Worked example — Why save a snapshot before diagnosis?

**Problem.** An engineer wants to investigate a pod failure after the pod has restarted or access to the cluster has ended.

**Documented constraints.** The [collection requirements](docs/collect-requirements.md) assign evidence gathering to the collector. The [diagnosis requirements](docs/diagnose-requirements.md) require the diagnosis engine to draw conclusions entirely from that evidence, without contacting the cluster.

**Current design.** [Collect](internal/collect/collect.go) builds a snapshot in memory. The [CLI](cmd/kubectl-culprit/main.go) can diagnose it immediately or save it as JSON for later. Writing a file is optional.

**My comparison.** The alternatives below are for study. Whether the original developers considered them is unknown.

| Approach | Can I replay the same evidence offline? | What if a rule needs another event? |
| --- | --- | --- |
| Current snapshot design | Yes, if I saved the snapshot. | I need another collection if the event was omitted. |
| Let each rule query Kubernetes directly | No, unless I also record the responses. | The rule can request the event if it still exists and access is available. |
| Let rules request extra data during live collection | Yes, if every extra response is saved. | I can gather more evidence, but I need to define how the rule behaves offline. |

**My judgment.** I would keep snapshots because the same failure can be investigated by a second engineer without cluster access. The cost is that a saved file can omit useful evidence and contain sensitive logs. A live query can help with missing evidence, but a restarted pod may already tell a different story.

**How to check.** Run these commands from the repository root. Look for the image name and the registry error in the explanation. The test checks whether two different pod states point to the same image.

```powershell
go run ./cmd/kubectl-culprit --from internal/diagnose/testdata/user-api.json
go test ./internal/diagnose -run '^TestDiagnose_UserAPIInBothStates$' -v
```

**When to revisit.** Review unexplained incidents. If the same missing evidence repeatedly prevents a diagnosis, investigate adding it to collection. Check how that affects collection time and what sensitive data the snapshot retains.

## Questions to explore

Start with one question. Copy the template below for each entry and write your prediction before reading the implementation.

- [ ] Why use Go? Compare with Python for distribution and Kubernetes integration.
- [ ] Why offer a CLI alongside a web UI? Compare an on-call engineer's workflow in each.
- [ ] Why use Cobra? Try describing the same flags with Go's standard `flag` package.
- [ ] Why use `client-go`? Compare calling `kubectl` and working directly with the API.
- [ ] Why separate collection and diagnosis? Challenge the worked example above.
- [ ] Why use built-in rules? Compare a local model on privacy, accuracy and explainability.
- [ ] Why link findings into cause chains? Compare a flat list of errors.
- [ ] Why keep cluster access read-only? Consider what could go wrong with an automatic fix.
- [ ] Why split the Go code into packages? Trace which packages would change for a new rule.
- [ ] Why use React? Compare the UI's interactions with what Go templates could support.

## Reusable template

### Why does Culprit use ___?

*Date • Author • Status (studying, proposed, accepted or superseded)*

1. **Problem** — Who needs this, and what gets harder without it?
2. **Constraints** — Which requirements matter most? Link to the evidence.
3. **Current design** — What does the code do? What do we know about the original reasoning?
4. **Alternatives** — What else could meet the same requirements?
5. **Trade-offs** — Compare each option on the same criteria. Which would you choose and what would you give up?
6. **Validation** — What test, measurement or user feedback would challenge your conclusion?
7. **Revisit** — What change would make another option preferable?

**Open questions and sources** — Add links and anything you still need to verify.

**1** - Devlopers who want it make an easier eperince debugging they kubtetnes culsters, I would also say people who want to use AI to help degbug but does not companies like anothropic or openAI to learn and train of their private and senstive data ex like the api keys, sercreats etc
**2** - Techinal
       Go 1.26.3.
       - Platform: Windows 64-bit
       docker 
       ## Security
        not sure
        ## Performance
        not sure
**3** - the code goes inside of the culster grabs information only what it needs and send's it back to the user api and gives the explation in plane english
**4** for altentives suits lightweight agents, and Python suits AI experiments.
**Trade-offs**  - 


## When a decision becomes official

For a significant team decision, create a separate Architecture Decision Record (ADR) with the date, status, context, choice and consequences. Link it to the relevant discussion or pull request. If the team changes direction later, link the old record to the new one so readers can follow the history.
