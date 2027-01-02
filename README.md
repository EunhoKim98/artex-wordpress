# ARTEX WordPress

**WordPress 플러그인 취약점 점검과 버그바운티 연구를 위한 자체 호스팅 도구입니다.**

이 프로젝트는 [BaaRai/ARTEX](https://github.com/BaaRai/ARTEX)를 클론한 뒤, **WordPress 플러그인 점검 도구로 확장한 파생 프로젝트**입니다. 원본의 멀티 에이전트, 작업 범위 제어, HTTP 증거 수집·재검증 기능을 기반으로 플러그인 설치부터 재현·보고까지 반복할 수 있는 환경을 구성합니다.

## 이 프로젝트에서 추가·변경한 내용

| 영역 | 반영 내용 | 상세 문서 |
| --- | --- | --- |
| WordPress 테스트베드 | WordPress·MariaDB·WP-CLI·Mailpit을 별도 Docker 환경으로 구성. 플러그인 ZIP/슬러그/버전별 설치·삭제, 역할별 계정, 파일·DB 스냅샷·복원·초기화 지원 | [테스트베드 가이드](testbed/wordpress/README.md) |
| ARTEX ↔ WordPress 연결 | 작업별 호스트·IP·포트 범위 등록과 브라우저 대상 승인 핀 점검, 패널·워커·egress 프록시 통신 검사. Docker Desktop의 작업 파일 공유 수정 | [연결 및 검증](testbed/wordpress/README.md#artex에서-사용) |
| Ego Lite 작업 브라우저 | Windows Ego Lite의 작업별 프로필·프록시·라이브 화면 연동. 키보드·마우스 입력 순서 보장, 탐색 오류·승인 안내, 종료 상태 정리. Playwright MCP 인터페이스 유지 | [Ego 연동](docs/ego-browser.ko.md) |
| ChatGPT 구독 OAuth | System → LLM → 연결 인증에서 계정 로그인·모델 조회·연결 테스트·등록 및 활성화. 로그인과 모델 선택을 분리하고 기존 프로필 중복 등록 방지 | [OAuth 설정](docs/chatgpt-subscription.md) |
| Daybreak 등급 설정·검증 | OAuth·Responses 모델 편집에서 Blue/Red/Standard 선택, 저장 후 대화·Task 요청에 반영. 요청 등급과 실제 적용 등급을 구분해 표시. 사이버 정책·접근 권한 거절은 별도로 안내하며 자동 재시도·모델 전환 중단 | [Daybreak 설정과 검증](docs/daybreak.ko.md) |
| OpenAI 모델 호환성 | 공식 OpenAI의 GPT-5·GPT-6·o 계열에서 출력 제한 필드가 비어 있으면 `max_completion_tokens` 적용 | [운영 검증 결과](docs/verification-2026-12-31.ko.md) |
| 모든 에이전트의 스킬 기본 선택 | Auto를 포함한 모든 에이전트에 모든 스킬을 기본 활성화. 새 스킬·새 에이전트에도 적용하며, 수동 체크 해제는 재시작 후에도 유지 | [스킬 설정 화면](http://127.0.0.1:8787/system/skills/) |
| Wordfence Resourceful 연구 제한 | Planner가 매 회차 필수 스킬을 실제 호출하고, 공식 플러그인 메타데이터와 정책 사전 판정을 통과한 작업만 배정. 현재 기간에는 High Threat만 허용하며 SQLi·XXE는 보류 | [정책과 운영](docs/wordfence-resourceful.ko.md) |
| 채팅 태스크 예시 | `/chat` 새 대화에 대상 선정·특정 플러그인 점검용 한국어 예시 표시. 기존 대화에서도 입력창의 ‘태스크 예시’로 추가·수정 후 전송 | [채팅 화면](http://127.0.0.1:8787/chat/) |
| Wordfence 보고서·첨부 | 제출 양식별 초안 자동 작성·수동 편집·미리보기, 실제 유형 ID·CWE 검색, Markdown·JSON·증적 ZIP 다운로드, 영상·증적 첨부와 무결성 검사 | [보고서와 녹화 계획](docs/wordfence-reports-and-video.ko.md) |
| 후보·증거·중복 판정 | 후보 종결 근거와 재개 조건, 결함 식별 정보와 코드 위치 보존. HTTP 메서드 및 WordPress `action`을 구분해 중복 병합 보완 | [구현 내용](docs/strix-adoption-implementation.ko.md) |
| 변경분 검사와 평가 | quick/standard/deep 실행 프로필, Git 변경분 검사 CLI, SARIF 내보내기, 수정 전후 검증, 반복 평가 실행기와 CI 예제 추가 | [구현·사용법](docs/strix-adoption-implementation.ko.md), [CI 예제](scripts/ci/artex-review.yml.example) |

후보·증거 처리 개선은 [Strix 비교 및 반영 계획](docs/strix-comparison-adoption-plan.ko.md)을 바탕으로 구현했습니다. 실제 LLM 기반 발견률·비용의 전후 비교는 아직 수행하지 않았습니다. WordPress hook/REST 전용 소스 추출기와 전용 평가 코퍼스는 후속 과제입니다.

## 시작하기

Windows PowerShell과 Docker Desktop 기준입니다. ARTEX 코드와 WordPress 테스트베드 코드는 이 저장소에서 함께 관리합니다.

```powershell
git clone https://github.com/EunhoKim98/artex-wordpress.git
cd artex-wordpress
Copy-Item .env.example .env
```

`.env`의 `POSTGRES_PASSWORD`와 `ARTEX_RUNNER_TOKEN`을 각각 새 비밀값으로 설정하세요. Windows에서 값 생성과 최초 관리자 설정은 [설치 가이드](INSTALL.md)를 참고하세요. 기존 설치를 업데이트할 때는 현재 `.env`를 유지합니다.

```powershell
docker compose -f docker-compose.yml -f docker-compose.desktop.yml build artex artex-runner
docker compose -f docker-compose.yml -f docker-compose.desktop.yml --profile build-only build artex-worker artex-egress-proxy
docker compose -f docker-compose.yml -f docker-compose.desktop.yml up -d

powershell -NoProfile -ExecutionPolicy Bypass -File .\testbed\wordpress\lab.ps1 start
```

이 명령은 기본 브라우저 구성으로 시작합니다. **Ego Lite를 사용하려면** [Ego 연동 가이드](docs/ego-browser.ko.md)에 따라 Windows 브리지를 먼저 실행한 후, 시작·재시작 명령에 `-f docker-compose.ego.yml`을 추가합니다. 브리지 빌드에는 Go 또는 사전 빌드한 브리지 실행 파일이 필요합니다. Linux에서는 Desktop overlay 없이 기본 Compose 파일을 사용합니다.

| 서비스 | 기본 주소 |
| --- | --- |
| ARTEX | http://127.0.0.1:8787/ |
| 모델 등록 | http://127.0.0.1:8787/system/llm/ |
| WordPress 관리자 | http://127.0.0.1:8880/wp-admin/ |
| 테스트 메일함 | http://127.0.0.1:8025/ |
| ARTEX 컨테이너에서 사용할 WordPress 대상 | `http://host.docker.internal:8880/` |

최초 ARTEX 관리자 등록 후 모델 프로필을 연결하세요. WordPress의 생성된 역할별 계정은 로컬 `keys/wordpress-lab-access.json`에 저장됩니다.

## 플러그인 점검 흐름

1. WordPress 관리자 화면에서 플러그인 ZIP을 업로드하거나 `lab.ps1 plugin-install`로 버전을 고정해 설치합니다.
2. `lab.ps1 snapshot -Name before-test`로 검사 전 상태를 저장합니다.
3. ARTEX 작업의 대상을 `http://host.docker.internal:8880/`로 지정하고 플러그인·버전·점검할 역할을 목표에 명시합니다.
4. 해당 작업의 범위를 승인한 뒤 `lab.ps1 verify`로 통신을 확인합니다. `lab.ps1 connect -TaskId 작업번호`로 범위를 등록하려면 가이드의 ARTEX 접속 설정이 필요합니다.
5. 작업을 실행하고 역할별 재현, HTTP 증거와 재검증 결과를 검토해 보고서를 준비합니다.
6. 다음 검사를 위해 스냅샷을 복원하거나 테스트베드를 초기화합니다. `restore`와 `reset`은 현재 실습 데이터를 교체하므로 보존할 상태를 먼저 스냅샷으로 저장하세요.

명령의 전체 옵션과 계정·범위 설정은 [WordPress 테스트베드 가이드](testbed/wordpress/README.md)를 참고하세요. 플러그인 삭제 후에도 DB 설정이 남을 수 있으므로 깨끗한 비교에는 복원 또는 초기화를 사용합니다.

## 문서와 변경 기록

- [WordPress 테스트베드 운영](testbed/wordpress/README.md)
- [Ego Lite 작업 브라우저](docs/ego-browser.ko.md)
- [ChatGPT 구독 OAuth](docs/chatgpt-subscription.md)
- [Daybreak 등급 설정과 실제 적용 확인](docs/daybreak.ko.md)
- [Wordfence Resourceful 필수 스킬·사전 판정](docs/wordfence-resourceful.ko.md)
- [Wordfence 제출 보고서·증적 다운로드·재현 영상 계획](docs/wordfence-reports-and-video.ko.md)
- [Strix 비교 계획](docs/strix-comparison-adoption-plan.ko.md) · [구현 내용](docs/strix-adoption-implementation.ko.md)
- [반복 평가 도구](scripts/benchmark/README.md) · [에이전트 실행 격리](docs/SANDBOX.md)
- [2026-12-31 운영 검증 결과와 미검증 항목](docs/verification-2026-12-31.ko.md)
- [2027-01-01 OAuth 연결 수정·실제 계정 검증](docs/verification-2027-01-01-oauth.ko.md)

기능을 추가하거나 동작·설정을 변경할 때는 이 README의 변경 사항 표와 관련 상세 문서를 함께 갱신합니다. `.env`, 계정·OAuth 토큰·페어링 키, 플러그인 ZIP, DB·파일 스냅샷과 실행 결과는 Git에 포함하지 않습니다.

## 원본과 라이선스

원본 프로젝트는 [BaaRai/ARTEX](https://github.com/BaaRai/ARTEX)이며, 원본 작성자와 기여자의 저작권·고지를 유지합니다. 이 파생 프로젝트는 [GNU AGPL-3.0](LICENSE)을 따릅니다. 번역 README는 원본 프로젝트 설명을 보존한 문서이며, 이 저장소의 변경 사항은 이 README를 기준으로 합니다.

점검은 소유하거나 허가받은 테스트 환경과 바운티 프로그램의 허용 범위에서 수행하세요.
