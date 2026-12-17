# ide8flow

**From imagination to interface.**

Design websites, app screens and components in a self-hosted visual editor. Start with a blank canvas, a prompt or a screenshot. You and your AI agent edit the same HTML and CSS.

![ide8flow Studio showing three linked mobile screens for a trail guide, the design inspector and the prompt editor](docs/studio.png)

## Run locally

With [Go 1.26 or newer](https://go.dev/dl/) installed, run

```sh
git clone https://github.com/13constant/ide8flow.git
cd ide8flow
go run .
```

Open [localhost:8080](http://127.0.0.1:8080). The Go server includes the frontend and stores your projects in SQLite. You can also run `docker compose up --build` from the repository directory.

## Make your first screen

1. Choose **Start blank** and name your project. Select **Build by hand** to add layouts, text, images and links. Manual editing works without an account or API key.
2. For AI design, connect OpenRouter in **Settings** or [configure a compatible provider](docs/self-hosting.md#configuration). Attach a reference with a model that accepts images. For original artwork, choose an optional [image model and request limit](docs/studio.md#generate-artwork). Provider charges may apply.
3. Double-click a screen to edit an element or preview a flow. Export linked HTML and CSS as a ZIP, or share a revocable preview.

The editor builds browser frontends. Authentication, databases and other application logic for your exported project are up to you.

[Studio guide](docs/studio.md) · [Self-hosting](docs/self-hosting.md) · [Agent API](docs/agents.md) · [Contributing](CONTRIBUTING.md) · [Security](SECURITY.md)

## License

[Apache License 2.0](LICENSE). See [NOTICE](NOTICE) for third-party credits and licenses.
