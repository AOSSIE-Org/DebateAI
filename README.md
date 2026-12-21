<!-- Don't delete it -->
<div id="readme-top"></div>

<!-- Organization & Project Logos -->
<p align="center">
  <img src="frontend/public/aossie-logo.svg" height="130" alt="AOSSIE Logo" />
  &nbsp;&nbsp;&nbsp;&nbsp;
  <img src="frontend/public/debateai-logo.svg" height="130" alt="DebateAI Logo" />
</p>

<!-- Live at URL (To be configured later) -->
<p align="center">
  <!-- Live at URL will be configured later -->
  <a href="https://hub.debateai.aossie.org/">
    <img src="https://img.shields.io/badge/DebateAI Landing Page-Live_at_URL-228B22?style=for-the-badge&labelColor=FFC517" alt="DebateAI Live at URL" />
  </a>
  <a href="https://debateai.aossie.org/">
    <img src="https://img.shields.io/badge/DebateAI-Live_at_URL-228B22?style=for-the-badge&labelColor=FFC517" alt="DebateAI Live at URL" />
  </a>
</p>

<!-- Community & Social Handles -->
<p align="center">
  <a href="https://discord.gg/hjUhu33uAn"><img src="https://img.shields.io/discord/1022871757289422898?style=flat&logo=discord&logoColor=white&label=Discord%20AOSSIE&labelColor=5865F2&color=57F287" alt="Discord AOSSIE"/></a>
  &nbsp;
  <a href="https://x.com/aossie_org"><img src="https://img.shields.io/twitter/follow/aossie_org" alt="X Badge"/></a>
  &nbsp;
  <a href="https://www.linkedin.com/company/aossie/"><img src="https://img.shields.io/badge/LinkedIn_AOSSIE-black?style=flat&logo=LinkedIn&logoColor=white&color=0A66C2" alt="LinkedIn Badge"/></a>
  &nbsp;
  <a href="https://www.youtube.com/@AOSSIE-Org"><img src="https://img.shields.io/badge/Subscribe_to_AOSSIE-red?style=flat&logo=youtube&logoColor=white" alt="Subscribe to AOSSIE"/></a>
</p>

---

## About DebateAI

**DebateAI** is an AI-enhanced, real-time debating platform designed to sharpen communication skills. Whether competing against human opponents or LLM-powered AI challengers, users can participate in structured debates that mimic formal competitions.

### Key Features

- **User vs. User Debates**
  - Real-time debates via **WebSockets**, **WebRTC** (audio/video/text)
  - Structured formats: **opening**, **cross-exam**, and **closing**

- **User vs. AI Debates**
  - LLM-generated counterarguments that adapt to your input

- **Custom Debate Rooms**
  - Create private, topic-specific debate spaces

---

## Community & Discussion

If you have questions, feedback, or want to discuss ideas before building:
- **AOSSIE Discord Server:** [https://discord.gg/hjUhu33uAn](https://discord.gg/hjUhu33uAn)
- **Discord Channel:** `#AI for Debate` channel in the [AOSSIE Server](https://discord.com/channels/1022871757289422898/1312986807914463252)
- **GitHub Issues:** [https://github.com/AOSSIE-Org/DebateAI/issues](https://github.com/AOSSIE-Org/DebateAI/issues)

---

## Project Setup Guide

You can run DebateAI locally using either **Docker Compose** (recommended for a one-command full-stack environment) or via **Manual Local Setup**.

---

### Prerequisites

| Tool | Version / Requirement | Notes |
| :--- | :--- | :--- |
| **Git** | Latest | Version control |
| **Docker & Docker Compose** | Latest | **Recommended** for one-command full-stack setup |
| **Go** | `1.20` or higher (`1.24` recommended) | Required for manual backend setup |
| **Node.js & npm** | `Node.js 20+` & `npm 9+` | Required for manual frontend setup |
| **MongoDB** | `6.0+` (or MongoDB Atlas URI) | Required for manual backend setup |
| **Redis** | `7.0+` (local or remote) | Required for sessions/caching in manual setup |

---

### Option 1: Quick Start with Docker (Recommended)

DebateAI includes pre-configured Dockerfiles (`backend/Dockerfile.dev`, `frontend/Dockerfile.dev`) and a root `docker-compose.yml` that starts:
- **Backend Service** (Go Gin server on port `1313`)
- **Frontend Service** (Vite + React dev server on port `5173`)
- **MongoDB Service** (Port `27017`)
- **Redis Service** (Port `6379`)

#### 1. Setup Environment Files

```bash
# 1. Setup Backend environment & config:
cd backend
cp .env.example .env
cp config/config.prod.sample.yml config/config.prod.yml
cd ..

# 2. Setup Frontend environment:
cd frontend
cp .env.example .env
cd ..
```

Configure your credentials inside `backend/.env` and `frontend/.env` as needed:
- `backend/.env`:
  - `GEMINI_API_KEY`: API key for AI debate features
  - `JWT_SECRET`: Secret key for signing authentication tokens
  - `GOOGLE_CLIENT_ID`: Google OAuth client ID
- `frontend/.env`:
  - `VITE_BASE_URL`: `http://localhost:1313`
  - `VITE_API_URL`: `http://localhost:1313`
  - `VITE_GOOGLE_CLIENT_ID`: Google OAuth client ID

#### 2. Run with Docker Compose

From the root project directory:

```bash
docker compose up --build
```

To run in detached (background) mode:

```bash
docker compose up -d --build
```

- **Frontend:** [http://localhost:5173](http://localhost:5173)
- **Backend Server:** [http://localhost:1313](http://localhost:1313)
- **MongoDB:** `localhost:27017`
- **Redis:** `localhost:6379`

To stop:

```bash
docker compose down
```

---

### Option 2: Manual Local Setup

See the [prerequisites](#prerequisites) above (Go, Node.js & npm, MongoDB, Redis).

---

### Backend Configuration

#### 1. Create Backend Config & Environment Files

```bash
cd backend
cp .env.example .env
cp config/config.prod.sample.yml config/config.prod.yml
```

#### 2. Configure MongoDB

Update `backend/config/config.prod.yml` with a valid MongoDB connection string:

```yaml
database:
  uri: "<YOUR_MONGODB_URI>"
```

Without a valid MongoDB URI, the backend will fail to start.

#### 3. Configure Redis

Update `backend/config/config.prod.yml` with your Redis address:

```yaml
redis:
  addr: "localhost:6379"
  password: ""
  db: 0
```

#### 4. Configure Gemini API (Optional)

Configure your Gemini API key for AI debate features:

```yaml
gemini:
  apiKey: "<YOUR_GEMINI_API_KEY>"
```

Also set the JWT secret, SMTP, or Google OAuth Client ID as needed.

#### 5. Run the Backend Server

From the `backend` directory, download the Go dependencies and start the server:

```bash
go mod download
go run cmd/server/main.go
```

The server will start on the port defined in the config file (default: `1313`).

> **Note:** Do **not** commit `config.prod.yml` or `.env` to version control.

---

### Frontend Configuration (React + Vite)

#### 1. Navigate to the Frontend Directory and Install Dependencies

```bash
cd frontend
npm install
```

#### 2. Setup Environment Variables

Copy the example environment file:

```bash
cp .env.example .env
```

Ensure `frontend/.env` contains the required URLs:

```env
VITE_BASE_URL="http://localhost:1313"
VITE_API_URL="http://localhost:1313"
VITE_GOOGLE_CLIENT_ID="<YOUR_GOOGLE_OAUTH_CLIENT_ID>"
```

#### 3. Start the Development Server

```bash
npm run dev
```

The frontend will run on [http://localhost:5173](http://localhost:5173).

---

## Testing & Code Quality

Before submitting any changes, verify that your code compiles, passes tests, and satisfies the linting standards.

**Backend** (from the `backend/` directory):

```bash
cd backend
go mod download   # download dependencies
go build ./...    # build check
go vet ./...      # Go vet linter
go test ./...     # automated tests
```

**Frontend** (from the `frontend/` directory):

```bash
cd frontend
npm run lint      # ESLint
npm run build     # TypeScript build check
```

---

## Architecture & Tech Stack

- **Backend**:
  - Language: **Go** (`1.24`)
  - Web Framework: **Gin**
  - Real-Time Communication: **WebSockets** & **WebRTC**
  - Authorization: **Casbin RBAC**
  - Database: **MongoDB**
  - Caching & State: **Redis**
  - AI Engine: **Google Gemini API** (`google.golang.org/genai`)
- **Frontend**:
  - Core: **React 18** with **TypeScript**
  - Bundler: **Vite**
  - Styling: **Tailwind CSS**
  - Component Primitives: **Radix UI**
  - State Management: **Jotai**
  - Networking: **Axios**, **Socket.IO Client**, **Reconnecting WebSocket**

---

## Contribution Guidelines

Please follow AOSSIE's [Contribution Guidelines](CONTRIBUTING.md). Project-specific rules:

- **Sign off your commits** to comply with the Developer Certificate of Origin: `git commit -s -m "feat: your commit message"`.
- **Video demonstration:** if your Pull Request introduces UI/UX changes, user interactions, or new features, record a short video demo (e.g., using [Loom](https://www.loom.com/), OBS, or an equivalent screen recording tool) and attach the link or embed the recording in the PR description.
- Open PRs against `main`.

For key contacts, mentors, and maintainers, see [`MAINTAINER.md`](MAINTAINER.md).

---

## License

MIT © [AOSSIE](https://aossie.org)
