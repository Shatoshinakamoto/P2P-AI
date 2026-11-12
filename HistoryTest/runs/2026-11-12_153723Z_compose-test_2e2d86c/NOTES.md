# Notes for 2026-11-12_153723Z_compose-test_2e2d86c

## 2026-11-12 15:47 UTC

Analysis: 7 of 9 mutants were caught. (1) 'exec policy in the runner' was not caught: the route and agent runs check GATEWAY_EXEC before the runner, so only a direct test of the runner can see it; TestComposeRunnerRechecksTheSwitches was added (runner with the switch off, EXEC admin with a user key, EXEC off, no key). (2) 'node message replaced' was a bad mutant, not a gap: the sed left a variable unused, so the copy did not build (the script reported it as not caught, as designed). Both are re-run in the next compose-test mutation run. Scratch script steps: per mutant, git archive HEAD of P2P-AI-Gateways/Go, deploy/toolkits and the node's toolkits.go into a temp folder; one fixed sed expression that must change exactly one line; go test -count=1 -run <tests> ./internal/gateway/; caught only when a test reports --- FAIL.
