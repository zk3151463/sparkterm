<p align="left"><a href="README.md">English</a> · <a href="README_ZH.md">简体中文</a> · <a href="README_ZH_TW.md">繁體中文</a> · <strong>한국어</strong> · <a href="README_JA.md">日本語</a></p>

<p align="center">
  <a href="https://zk3151463.github.io/sparkterm/"><img alt="웹사이트" src="https://img.shields.io/badge/%EC%9B%B9%EC%82%AC%EC%9D%B4%ED%8A%B8-zk3151463.github.io%2Fsparkterm-1984FC"></a>
  <a href="https://github.com/zk3151463/sparkterm/releases/latest"><img alt="최신 릴리스" src="https://img.shields.io/github/v/release/zk3151463/sparkterm?color=1984FC"></a>
  <a href="https://github.com/zk3151463/sparkterm"><img alt="GitHub" src="https://img.shields.io/badge/GitHub-zk3151463%2Fsparkterm-181717"></a>
  <a href="https://github.com/zk3151463/sparkterm/stargazers"><img alt="Stars" src="https://img.shields.io/github/stars/zk3151463/sparkterm?color=1984FC"></a>
</p>

<h1 align="center">SparkTerm · 拾光终端</h1>

**만커(Manke)가 만든 AI 비서 내장 로컬 터미널.**

SparkTerm은 이 컴퓨터의 셸을 위한 네이티브 UI 터미널입니다. 탭과 분할 창을 지원하고, 터미널 바로 옆에 AI 비서가 붙어 있어 터미널 출력을 읽고 명령을 다시 입력해 실행합니다. 원격 호스트를 설정할 필요가 없습니다.

© 만커(Manke). 라이선스는 [LICENSE](LICENSE)를 참고하세요.

## 기능

- **터미널**: 탭, 자유로운 분할, 검색, 드래그로 순서 변경. 트루컬러, 넓은 문자, 입력기; 키워드 강조, 줄 번호, 타임스탬프; 내장 색상 테마 10종과 `.itermcolors` 가져오기; 출력 인코딩, 글꼴, 확대/축소; 셸 기록 제안과 경로 자동 완성; tmux / vim / htop 마우스 조작.
- **로컬 셸**: 제목 표시줄에서 기본 셸을 바로 열고, 새 탭 메뉴·트레이·명령 팔레트에서 감지된 모든 셸(Windows의 PowerShell, CMD, Git Bash, WSL; macOS / Linux에 설치된 셸)을 선택할 수 있습니다.
- **명령 완료 알림**: 백그라운드 탭에서 끝난 명령은 탭에 표시됩니다. 0이 아닌 종료 코드는 빨간색으로 강조되며 실행 시간도 함께 보여 줍니다.
- **로컬 파일**: 파일 패널이 터미널 옆에서 이 컴퓨터의 파일을 탐색하고 편집하며, AI 비서도 그 파일을 읽고, 쓰고, 목록을 보고, 검색할 수 있습니다.
- **작업 공간 설정**: 셸과 작업 디렉터리, 시작 명령, 환경 변수를 하나의 설정으로 저장해 두고 사이드바에서 한 번에 엽니다.
- **AI 비서**: 터미널마다 대화를 열어 출력을 읽고 명령을 입력합니다. 확인 / 자동 승인 / 전체 접근 권한 모드; 검토 모델, 도구 호출 한도, 제한 시간을 설정할 수 있고, 이미지와 파일을 첨부할 수 있습니다.
- **에이전트 연동**: 내장 비서, 로컬 ACP 에이전트(Claude Code, Codex, Grok, Gemini CLI 등), MCP와 Skill 연동. Claude Code, Codex, OpenCode 등 주요 AI 도구를 원클릭으로 설치할 수 있습니다. API 키 등 비밀 값은 로컬 암호화 저장소에 보관하며 시작 시 자동으로 열립니다(잠금 해제 불필요).
- **시스템 정보**: 시스템 모니터와 프로세스 패널이 이 컴퓨터의 CPU, 메모리, 디스크, 네트워크, 프로세스를 직접 읽습니다. SSH가 필요 없습니다.
- **보조 도구**: 명령 기록, 스니펫, 브로드캐스트 입력, 세션 로그; 단축키는 자유롭게 바꿀 수 있습니다.
- **모양**: 밝게 / 어둡게 / 시스템 설정 따르기, 배경 이미지, 반투명, 인터페이스 확대/축소; 다섯 가지 인터페이스 언어.
- **보안**: 개인정보 보호 모드, 잠금 해제 없이 자동으로 열리는 암호화된 비밀 저장소.

## 사용

```sh
# 소스에서 실행 (Go 1.27.3 필요, GOTOOLCHAIN으로 받을 수 있음)
go run .

# 데이터 디렉터리 지정
SPARKTERM_DATA_DIR=/tmp/sparkterm-data go run .
```

처음 실행하면 로컬 셸이 바로 열립니다. 제목 표시줄의 **AI 비서** 버튼을 누르거나 앱 단축키를 사용하면 현재 터미널 옆에 비서 패널이 열립니다. 오른쪽 레일의 시스템 모니터와 프로세스 패널은 2초마다 갱신되며, 패널의 새로 고침 버튼으로 즉시 읽을 수도 있습니다.

## 빌드와 개발

```sh
# 로컬 전용 개조 관련 테스트 확인
go test ./internal/app -run '^TestLocalOnly' -count=1
go vet ./internal/app

# locales/*.json 수정 후 언어 카탈로그 재생성
GOFLAGS=-mod=mod go run github.com/egoist/mygo/cmd/mygo generate

# 설치 패키지 만들기
go tool mygo build -platform windows/amd64 -o dist
```

로컬 전용 모드는 `main.go`의 `app.Platform{LocalOnly: true}`로 켜집니다. 인터페이스 필터링은 `internal/app/localmode.go`, `localsidebar.go`와 각 진입점의 `localOnly` 분기에 모여 있습니다.

## 라이선스

© 만커(Manke). 자세한 내용은 [LICENSE](LICENSE)를 참고하세요. SparkTerm은 오픈소스 프로젝트 `sshyard`(AGPL v3)를 기반으로 개발되었으며, 해당 상위 코드베이스는 자체 라이선스를 따릅니다.
