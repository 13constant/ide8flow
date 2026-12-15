---
name: confirmation
description: Show a transaction outcome, next action and return path without inventing records.
metadata:
  triggers: confirmation, receipt, order complete, success, order status, my tickets, ticket wallet
---

- Separate a confirmed outcome, a pending result and a missing record. Choose the state justified by the supplied data.
- Group known reference, fulfillment details and next steps. Provide a link back to orders or tickets and a clear path for help.
- When no transaction exists, show where a receipt or ticket will appear. Never generate a plausible confirmation number, barcode or payment status.
