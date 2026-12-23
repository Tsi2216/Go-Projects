# Module 4 closing reflection

## What I learned

During this module I practised building HTTP handlers in Go, separating domain code into packages, validating requests, applying middleware and writing tests. The capstone helped me connect those topics in one service instead of treating each exercise as a separate example.

## What I would improve

The current capstone uses in-memory stores, so data is lost when the process stops. I would replace those stores with a database, add migrations and integration tests, and make background-job delivery durable before using the service beyond a local demonstration. I would also add a real-time stream implementation and production-grade upload scanning if those remain requirements.

## What I will take into Module 5

I want to carry forward the habit of testing from a clean checkout, keeping handlers thin, documenting API behaviour, and recording limitations honestly.

*Before submitting, add one or two examples from your own work and change any sentence that does not describe your experience.*
