---
name: authentication
description: Design sign-in, registration and account recovery paths for returning or new users.
metadata:
  triggers: login, log in, sign in, sign up, signup, register, password, authentication, verification code
---

- Distinguish the returning path from account creation. Put recovery beside the relevant field and preserve the intended return destination.
- Use username, current-password, new-password or one-time-code autocomplete where appropriate. Allow pasting and use a single input for verification codes.
- Provide an accessible correction path and neutral failure copy. Do not simulate authenticated account details or collect secrets in prototypes.
