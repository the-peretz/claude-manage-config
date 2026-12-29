---
layout: default
title: Operator guides
---

# Operator guides

Claude Manage Config lets you preview policy changes locally or review them in a self-hosted dashboard before deploying signed packages to devices.

**[v0.1.0-beta.2 downloads and release notes](beta.md)**. Start with disposable machines. Check [supported features](capabilities.md) and [verification results](verification.md) before deployment.

## Review your first change

1. [Install the tools](installation.md) and [preview a sample policy](quick-start.md) without changing machine settings.
2. [Set up the server](server.md). Open **New draft** and [choose a template or edit YAML](editor.md).
3. In beta.2, [preview the changes](editor.md#preview-before-submitting). Submit the draft and review each file. Leave the rollout blank for this first exercise so approval assigns nothing to devices.

![Dashboard showing permission and agent changes before approval](release-review.png)

## Deploy and monitor

**[Deploy with MDM](mdm.md)** — Prepare a pilot with Jamf Pro, Microsoft Intune, JumpCloud or a generic command runner. Check platform coverage, verify the intended release and plan removal.

[Plan a staged rollout](rollouts.md), [install and verify signed files](agent.md) and [review fleet status](fleet.md). Device reports confirm installed files. They cannot confirm which settings Claude Code enforces.

In beta.2, [schedule assignments](rollouts.md#schedule-new-assignments), [route notifications](integrations.md#deployment-notifications) and [download compliance evidence](compliance.md).

## Connect your workspace

- [Configure OIDC or SAML](sso.md) for single sign-on.
- [Manage integrations](integrations.md) to select preconfigured GitHub and OTLP profiles or toggle single sign-on.
- [Submit drafts from the CLI or API](api.md).

[Source repository](https://github.com/the-peretz/claude-manage-config) · [Security guidance](https://github.com/the-peretz/claude-manage-config/blob/main/SECURITY.md)
