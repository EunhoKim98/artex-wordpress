# ARTEX 작업 브라우저: Windows Ego Lite

ARTEX의 작업 브라우저를 Windows에 설치된 Ego Lite에 연결하는 선택 기능이다.
Playwright MCP는 도구 인터페이스로 유지하고, 브라우저 프로세스를 Windows의
`ego.exe`로 변경한다. Ego의 `ego-browser` SDK로 MCP 도구를 교체하는 기능은 아니다.

현재 상태: Windows Ego Lite **0.6.6.32**로 실제 브리지 실행을 검증했다.
전용 프로필 생성, CDP 연결, 작업 프록시를 통한 HTTP 탐색, 스크린샷,
라이브 화면 스트림과 프레임 응답이 정상 동작한다. 설치된 Ego를 대상으로
실행하는 선택적 통합 테스트도 제공한다. Playwright MCP 0.0.86의 초기화,
도구 조회, `browser_navigate`, `browser_snapshot`도 실제 Ego에서 검증했다.
그 외 도구 전체와 로그인/인수인계의 종단 간 검증은 별도다.

## 구성

```text
ARTEX의 Playwright MCP → ARTEX의 작업별 CDP 게이트 → Windows 브리지 → Ego Lite
Ego HTTP/CONNECT → Windows 로컬 프록시 → 인증된 WebSocket → ARTEX 작업별 프록시
```

- Ego는 Windows/macOS용이다. Linux 지원은 공식 저장소 로드맵에 있으므로 Linux Docker
  컨테이너의 Chromium 실행 파일 경로를 Ego로 바꾸는 방법을 사용하지 않는다.
- Windows 브리지는 `127.0.0.1:9477`에서만 수신한다. Docker Desktop의
  `host.docker.internal`을 통해 패널이 접근한다. 이 경로의 실제 도달 여부는 환경에서 확인해야 한다.
- 브리지의 공유 페어링 키는 `keys/ego-bridge.token`에 저장한다. Git에 포함하지 않는다.
  브리지는 임의 실행 파일/인수/개인 프로필을 API 요청에서 받지 않는다.
- ARTEX 콜백은 단기 작업별 capability 토큰으로 인증한다. 사용자 JWT를 Windows에
  복사하지 않는다. 세션 종료 시 콜백 권한과 연결을 폐기한다.
- 작업별 프로필은 `%APPDATA%\ARTEX\ego-profiles` 아래에 별도로 저장한다.
  같은 작업의 로그인은 유지되며, 한 번에 하나의 작업 브라우저만 실행한다.
  작업이 바뀌면 이전 프로세스를 닫고 다른 프로필을 사용한다.
- Ego가 일반 페이지 없이 native browser UI만 띄우는 경우에는 ARTEX가 초기 빈
  작업 탭을 만들고 활성화한다. 기존 페이지는 CDP snapshot으로 복원하며,
  라이브 뷰를 시작할 때 해당 작업 페이지를 앞으로 가져와 화면을 그리게 한다.
- 작업 범위, 대상 게이트, DNS/IP 검증, 캡처 CA SPKI, CDP 수집, 사람 제어권 처리는
  기존 ARTEX 경로를 사용한다. 일반 HTTP/CONNECT를 이 경로로 전달한다.
  QUIC와 프록시 외 WebRTC UDP를 제한하는 실행 인수도 사용한다.
  Windows 네이티브 앱에 Linux 컨테이너와 같은 OS 네트워크 격리가 적용되는 것은 아니다.

## 설치 및 실행

1. [공식 Ego Lite Windows 설치 페이지](https://lite.ego.app/ko)에서 설치한다.
   공식 배포 파일은 `https://cdn.ego.app/setup/windows/x64/egoliteSetup.exe`이다.
   서명 게시자는 `CITRO LABS PTE. LIMITED`여야 한다.
   개인 브라우저 데이터 가져오기나 기본 브라우저 변경은 이 연동에 필요하지 않다.
2. 저장소 루트에서 Go 1.26.12 이상으로 브리지를 빌드하고 실행한다.

   ```powershell
   powershell -NoProfile -File scripts/start-ego-bridge.ps1
   ```

   스크립트는 최초 실행 시 페어링 키를 생성한다. Go가 없다면 별도로 빌드한
   `dist/artex-ego-bridge.exe`가 필요하다. Linux/WSL에서도 교차 빌드할 수 있다.

   ```sh
   GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o dist/artex-ego-bridge.exe ./cmd/artex-ego-bridge
   ```

   자동 탐지가 실패하면 `-EgoExecutable 'C:\...\ego.exe'`를 지정한다.
   스크립트의 PowerShell 창을 유지한다. Ctrl+C로 브리지와 해당 작업 브라우저를 종료한다.
   Docker 포트를 변경했다면 `-ArtexUrl`과 Compose의 `ARTEX_EGO_CALLBACK_URL`을 함께 변경한다.
3. `.env`의 기존 배포 설정을 사용하여 Docker를 다시 빌드하고 실행한다.

   ```powershell
   docker compose -f docker-compose.yml -f docker-compose.desktop.yml -f docker-compose.ego.yml up -d --build
   ```

   `keys/ego-bridge.token`은 먼저 생성되어 있어야 한다. 토큰 파일 마운트는 읽기 전용이며,
   파일이 없을 때 디렉터리를 자동 생성하지 않는다. 이후 재시작에도 세 Compose 파일을 사용한다.
   Docker Desktop overlay는 패널과 실행기의 작업 디렉터리를 같은 named volume에
   두고 Linux 파일 권한 검사를 유지한다. Compose 2.24.4 이상의 `!override` 지원이 필요하다.
4. ARTEX의 Function → Browser에서 `Ego Lite` 배지를 확인한다. 로그인할 작업의
   **Task ID**를 입력하고 Start browser를 누른다. 또는 그 작업의 에이전트 브라우저
   호출로 시작한다. 작업이 없는 독립 세션은 허용하지 않는다.

일반 환경 변수로 설정하려면 `ARTEX_BROWSER_PROVIDER=ego`,
`ARTEX_EGO_BRIDGE_URL`, `ARTEX_EGO_CALLBACK_URL`, `ARTEX_EGO_BRIDGE_TOKEN_FILE`을
모두 지정한다. Docker Compose 기본 파일만 사용할 경우에는 위 override가 필요하다.
Ego 모드에서 구성 누락, 브리지 단절, 실행 실패 시 브라우저 도구를 중지하며
Chromium으로 자동 전환하지 않는다. 에이전트에게도 private `playwright-cli open` 대신
공유 browser MCP를 사용하도록 안내한다. 이는 프로세스 실행에 대한 OS 차단 규칙은 아니다.

## 연결 확인

Function → Browser에서 Task ID를 지정해 시작한 뒤 대상 주소를 입력한다.
Task Scope의 `exact_host` 등록은 네트워크 범위를 허용하지만 대상 승인 핀을
대체하지 않는다. 최초 탐색이 502로 실패하면 **System → Intercept → Approvals**에서
같은 작업·호스트·포트의 요청을 확인해 승인한 다음 Reload한다. WordPress 실습
대상은 `host.docker.internal:8880`이며 전체 호스트·포트를 허용할 필요는 없다.
`lab.ps1 connect`의 `browser_pin_ready`로 현재 주소에 대한 핀을 확인할 수 있다.

탐색의 CDP `errorText`는 화면 오류로 표시하고 승인 화면 링크를 제공한다.
브라우저가 종료되면 라이브 프레임·탭·작업 프로필·운영자/에이전트 제어권을
정리하고 연결된 화면에 새 상태를 전송한다.
라이브 뷰의 키보드·마우스 입력 배치는 앞선 전송이 끝난 뒤 다음 요청을 보내므로
지연된 요청 때문에 글자나 클릭 순서가 바뀌지 않는다. 실패한 입력을 자동 재전송하지는 않는다.

브리지를 실행한 Windows PowerShell에서 키를 출력하지 않고 상태를 확인한다.

```powershell
$pairingToken = (Get-Content -LiteralPath keys/ego-bridge.token -Raw).Trim()
Invoke-RestMethod http://127.0.0.1:9477/v1/health -Headers @{ Authorization = "Bearer $pairingToken" }
```

`provider=ego`, `installed=True`는 실행 파일의 존재만 뜻한다. 실제 연결 확인은 다음과 같다.

1. 허가된 테스트 대상이 있는 작업을 준비하고 Task ID로 브라우저를 시작한다.
2. Windows의 Ego 창과 ARTEX 라이브 화면이 같은 탭을 표시하는지 확인한다.
3. 에이전트의 browser MCP 탐색 후 캡처가 해당 작업에 기록되는지 확인한다.
4. Take over → 로그인 → Hand back으로 같은 프로필/탭이 이어지는지 확인한다.
5. 다른 작업으로 전환하면 쿠키가 공유되지 않는지 확인한다.
6. 브리지를 종료하면 연결이 해제되고 Chromium이 대신 실행되지 않는지 확인한다.

브라우저 시작에 실패하면 브리지 로그와 `DevToolsActivePort` 호환성을 확인한다.
현재 연동은 Ego가 Chromium의 전용 프로필/CDP 실행 인수를 지원한다는 조건이 있다.
실패한 경우 일반 Chrome으로 대체해서 성공으로 기록하지 않는다.

## 자동 검증

라이브 입력의 순서 보장과 WordPress 연결 도구의 핀 상태 검사는 각각
`web` 디렉터리의 `node --import ./scripts/register-alias.mjs --test src/lib/browser-input-queue.test.mjs`, 저장소 루트의
`powershell -NoProfile -ExecutionPolicy Bypass -File testbed/wordpress/connect.test.ps1`로 실행한다.

```sh
go test -race ./internal/egobridge
go test ./server -run 'TestEgo|TestSharedBrowser|TestBrowser' -count=1
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./cmd/artex-ego-bridge
```

브리지 테스트는 인증, 콜백 origin 제한, 작업 프로필 분리, CDP와 프록시 왕복,
활성 연결 폐기, 실제 서버 외부 핸들러를 통한 콜백 연결을 검증한다.
기본 테스트는 모의 CDP 서버를 사용한다. Windows에 설치된 Ego의 실제 호환성
시험은 다음과 같이 별도로 실행한다. 환경 변수가 없거나 Windows가 아니면 건너뛴다.

```powershell
$env:ARTEX_EGO_TEST_EXECUTABLE = 'C:/Program Files/Citro Labs/ego lite/Application/ego.exe'
go test ./internal/egobridge -run TestInstalledEgoTaskBrowser -v
```

같은 테스트에서 MCP 도구까지 확인하려면 `ARTEX_EGO_TEST_MCP_CLI`에 설치된
Playwright MCP의 `cli.js` 경로를 지정하고 Node.js를 PATH에 둔다. 이 테스트는
패키지를 다운로드하지 않는다. 검증에 사용한 MCP 버전은 Dockerfile과 같은 0.0.86이다.

이 시험은 임시 ARTEX 프로필과 자체 제공 HTTP 프록시를 사용하고 외부 대상에
접속하지 않는다. 제품 정보가 Chromium 코어 이름인 `Chrome/160.0.8195.45`로
나오는 것은 정상이며, 시작한 실행 파일은 서명된 `ego.exe`다.

2026-12-30 이 작업 환경에서 확인한 범위:

- Windows amd64 브리지 교차 빌드와 실제 Windows 프로세스 실행.
- Windows 및 Docker Desktop 컨테이너에서 인증된 `/v1/health` 접근 성공.
  Compose와 같은 `host.docker.internal:host-gateway` 설정으로도 확인했다.
  키가 없는 요청은 HTTP 401. 설치 전 `installed=false`, 설치 후 `installed=true`를 확인했다.
- 설치된 Ego를 사용하는 Windows 네이티브 테스트를 포함한 브리지 테스트 6건 통과.
- Go 브라우저 관련 테스트, 브리지 및 Ego 연동의 race 검사,
  변경 패키지 vet와 TypeScript 검사.
- Compose 파일의 결합 설정 검사와 PowerShell 스크립트 구문 검사.

확장된 테스트 중 발견된 기존 finding 모의 행 2곳은 새 source metadata 열을
포함하도록 갱신했다. DB를 사용하는 실제 작업 실행과 모델 성능 비교는 이 연결
검증에 포함하지 않았다. 최초 구현 당시의 설치 차단은 사용자가 공식 설치를
완료한 후 해소되었고, Windows 브리지는 별도 프로세스로 실행한다.

## 로컬 Docker 배포 검증

2026-12-30 Windows Docker Desktop / Compose 5.6.0에서 서버, 실행기, PostgreSQL을
소스 이미지로 빌드하고 실행했다. 관리자 웹 로그인과 인증된 health API,
패널과 실행기의 실제 작업 파일 공유를 확인했다. Docker 서버에서 Windows Ego를
작업 프로필로 실행한 후 HTTPS 페이지 탐색과 SSE 라이브 JPEG 프레임
(검증 프레임 51,283 bytes)을 확인하고 화면 내용도 직접 검토했다.

페이지가 없는 Ego 시작 상태는 회귀 테스트로 재현한 뒤 초기 탭 생성과 활성화로
해결했다. 설치된 Ego/MCP를 사용하는 네이티브 테스트는 두 차례 연속 통과했고,
Windows의 일시적인 SQLite 파일 잠금은 정상 stdio 종료와 제한된 임시 폴더 정리
대기로 처리한다. 이 정리는 해당 테스트가 생성한 프로필에만 적용한다.

이번 배포의 모델 API 설정은 비어 있으며, 자율 점검 실행이나 성과 측정은 하지
않았다. 브라우저 검증용 작업은 일시 정지하고 대상 게이트를 켠 상태로 남겼으며,
Turbo와 운영자 제어권은 해제했다. 재시작은 `.env`의 세 Compose 파일 설정을
유지한 채 `docker compose up -d`를 사용한다. Windows를 재부팅했다면 브리지도
다시 실행해야 한다.

공식 근거: [Ego Lite 저장소](https://github.com/citrolabs/ego-lite),
[Windows 설치 문서](https://github.com/citrolabs/ego-lite/blob/98d33c9de9d3a3d5dcfe1fe9cea64c8cf0feb29f/skills/ego-browser/references/install-windows.md).
