# ADR 003 — Scope reads and conceal inaccessible orders

Status: Accepted.

Customer order reads are scoped to the customer. Restaurant reads are scoped to the restaurant. Couriers see orders assigned to them and preparing, unassigned orders available for pickup. An inaccessible order returns 404 rather than disclosing that another user's order exists.
