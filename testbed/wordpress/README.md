# ARTEX WordPress 플러그인 테스트베드

Windows PowerShell에서 플러그인을 설치·교체·삭제하고, 재현 상태를 보존할 수 있는 로컬 실습 환경입니다. ARTEX 배포와 별도 Compose 프로젝트(`artex-wp-lab`)로 실행됩니다.

| 항목 | 주소/설정 |
| --- | --- |
| WordPress 관리자 | http://127.0.0.1:8880/wp-admin/ |
| 사이트 | http://127.0.0.1:8880/ |
| ARTEX 컨테이너에서 접근할 대상 | http://host.docker.internal:8880/ |
| 메일 확인함 | http://127.0.0.1:8025/ |
| 계정·비밀번호 | 프로젝트의 `keys/wordpress-lab-access.json` |
| 초기 구성 | WordPress 7.2.0, PHP 8.3, MariaDB 11.4.14, WP-CLI, Mailpit |

이미지는 digest로 고정했습니다. WordPress·플러그인 자동 업데이트는 꺼져 있으며 수동 업데이트는 가능합니다. DB와 SMTP 포트는 호스트에 공개하지 않고 웹 화면도 `127.0.0.1`에만 바인딩합니다. 컨테이너에 Docker 소켓이나 ARTEX 데이터·키를 연결하지 않습니다.

## 시작과 종료

저장소 루트에서 실행합니다. 아래 명령의 실행 정책 설정은 해당 PowerShell 프로세스에만 적용됩니다.

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File .\testbed\wordpress\lab.ps1 start
powershell -NoProfile -ExecutionPolicy Bypass -File .\testbed\wordpress\lab.ps1 status
powershell -NoProfile -ExecutionPolicy Bypass -File .\testbed\wordpress\lab.ps1 stop
```

첫 시작 때 관리자, 편집자, 작성자, 기여자, 구독자 계정을 서로 다른 비밀번호로 생성합니다. `lab_author` 소유의 공개·비공개·임시글도 생성합니다. 관리자 계정명은 `artex_admin`, 다른 계정명은 `lab_editor`, `lab_author`, `lab_contributor`, `lab_subscriber`입니다. 계정 정보는 위의 비공개 JSON 파일을 확인하세요. 무인증 검증에는 로그아웃한 브라우저를 사용합니다.

`start`와 `stop`은 플러그인·DB 상태를 유지합니다. 최초의 깨끗한 설치는 `backups/baseline`에 파일과 DB 스냅샷으로 저장됩니다. `start`를 반복해도 기존 계정 역할이나 설치한 플러그인을 덮어쓰지 않습니다.

## 플러그인 설치·교체·삭제

관리자 화면의 **Plugins → Add Plugin → Upload Plugin**에서 ZIP을 올릴 수 있습니다. 업로드 한도는 128MB입니다. CLI로는 WordPress.org 슬러그, 버전, 로컬 ZIP 또는 ZIP URL을 사용할 수 있습니다.

```powershell
# WordPress.org에서 설치하고 활성화
.\testbed\wordpress\lab.ps1 plugin-install -Plugin classic-editor -Activate

# 버전을 지정해 교체 (설치된 파일을 덮어씁니다)
.\testbed\wordpress\lab.ps1 plugin-install -Plugin classic-editor -Version 1.6.7 -Activate

# 유료/비공개 플러그인 등 직접 보유한 ZIP 설치
.\testbed\wordpress\lab.ps1 plugin-install -Plugin 'C:\plugins\target-plugin.zip' -Activate

# 비활성화하고 파일 삭제
.\testbed\wordpress\lab.ps1 plugin-delete -Plugin classic-editor

# 임의의 WP-CLI 명령 (스크립트 실행이 허용된 PowerShell 세션에서)
.\testbed\wordpress\lab.ps1 wp -WpArgs @('plugin', 'list', '--format=table')
```

스크립트를 직접 실행할 수 없는 기본 Windows 정책에서는 첫 예시처럼 `powershell -NoProfile -ExecutionPolicy Bypass -File ...` 형식으로 호출하면 됩니다. CLI 관리는 `--skip-plugins --skip-themes`를 사용하므로 일반 플러그인의 PHP 오류가 있어도 삭제·교체할 수 있습니다. `ARTEX Lab Helpers`는 메일 캡처와 업데이트 고정을 위한 필수 MU 플러그인입니다.

## 스냅샷·복원·완전 초기화

```powershell
.\testbed\wordpress\lab.ps1 snapshot -Name target-before-test
.\testbed\wordpress\lab.ps1 restore -Name target-before-test
.\testbed\wordpress\lab.ps1 restore -Name baseline
.\testbed\wordpress\lab.ps1 reset
.\testbed\wordpress\lab.ps1 manifest
```

스냅샷은 WordPress를 잠시 정지하고 DB와 전체 WordPress 파일을 함께 보존합니다. 버전·플러그인 목록도 `manifest.json`에 기록합니다. 같은 이름의 완성된 스냅샷은 덮어쓰지 않습니다.

`restore`는 현재 테스트베드의 DB·파일·메일 볼륨을 제거하고 지정한 스냅샷의 DB와 파일을 복원합니다. `reset`은 해당 볼륨을 제거하고 고정된 이미지로 깨끗하게 재설치합니다. **현재 실습 데이터와 메일은 사라집니다.** `packages`, `backups`, 비공개 설정과 계정 파일은 유지합니다. ARTEX의 컨테이너와 볼륨은 대상이 아닙니다. 스냅샷에는 계정 해시·업로드 파일이 있으므로 Git에 올리지 않습니다.

## ARTEX에서 사용

ARTEX 작업의 대상 URL은 `http://host.docker.internal:8880/`를 사용합니다. 컨테이너 내부의 `127.0.0.1`은 WordPress가 아닙니다. 브라우저에서는 `http://127.0.0.1:8880/`를 사용하면 됩니다. 이 두 호스트와 `localhost`만 WordPress 사이트 URL에 허용하여 로그인과 REST 링크가 접근 경로에 맞게 유지됩니다. 여러 역할을 동시에 비교할 때는 브라우저 프로필/세션을 분리하세요.

ARTEX의 작업 범위에는 **호스트와 해석된 사설 IP를 각각 8880 포트로 한정해 승인**해야 합니다. `start`는 현재 Docker 호스트 IP를 읽어 `runtime/artex-scope.json`을 생성합니다. Docker 네트워크가 바뀌었다면 다음 명령으로 갱신하세요.

```powershell
.\testbed\wordpress\lab.ps1 scope
```

JSON의 `task_scope` 두 항목을 해당 작업의 **Task Scope**에 추가합니다. `exact_host`는 `host.docker.internal`, `ip`는 현재 Docker 호스트 IP이며 두 항목의 포트는 모두 8880입니다. `scope_domains`/`scope_cidrs`는 런타임 정책에 사용되는 동일한 범위 표현입니다. 작업 범위 승인 없이 도메인만 지정하면 사설 IP에 대한 egress가 거절될 수 있습니다. 이 명령은 범위 예시를 생성하며 기존 ARTEX 작업이나 전역 정책을 변경하지 않습니다.

기존 작업에 범위를 자동 등록하려면 해당 작업 번호를 지정합니다. 로컬 ARTEX 접속 정보는 비공개 `keys/admin-access.json`의 `url`, `username`, `password`에서 읽습니다. 이 파일이 없거나 로그인 정보를 바꿨다면 파일을 갱신하거나 위의 UI 등록 방식을 사용하세요.

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File .\testbed\wordpress\lab.ps1 connect -TaskId 1
powershell -NoProfile -ExecutionPolicy Bypass -File .\testbed\wordpress\lab.ps1 verify
```

`connect`는 선택한 작업의 WordPress 호스트/IP와 지정 포트만 네트워크 범위에 등록하고 결과를 다시 조회합니다. 브라우저에 필요한 활성 대상 승인 핀이 같은 호스트·포트와 현재 Docker 호스트 IP를 포함하는지도 검사하여 `browser_pin_ready`로 표시합니다. 핀이 없거나 철회됐거나 IP가 바뀌었다면 경고를 출력합니다. 작업을 시작하거나 전역 네트워크 정책을 바꾸지 않습니다.

**네트워크 범위 등록과 브라우저의 대상 승인은 별개입니다.** 최초 연결에서는 다음 순서로 진행합니다.

1. Function → Browser에서 해당 **Task ID**를 입력하고 Start browser를 누릅니다.
2. 주소창에 `http://host.docker.internal:8880/wp-login.php`를 입력합니다.
3. 대상 승인 핀이 없다면 처음 탐색은 차단됩니다. [승인 화면](http://127.0.0.1:8787/system/intercept/approvals/)에서 해당 작업의 `host.docker.internal:8880` 요청만 승인합니다.
4. Browser 화면에서 Reload를 누릅니다. `connect -TaskId 작업번호`를 다시 실행해 `browser_pin_ready: true`를 확인할 수 있습니다.

호스트 전체나 모든 포트를 승인할 필요는 없습니다. 대상 핀 철회 후에는 브라우저가 다시 승인을 요구합니다. Docker 호스트 IP가 바뀌었다면 범위를 갱신하고 대상 승인도 새 주소로 갱신하세요.

`verify`는 기본 포트 구성을 기준으로 WordPress → ARTEX의 공개 상태 확인, ARTEX 패널 → WordPress, 패널 → runner, 실제 임시 워커 → egress 프록시 → WordPress REST 요청을 검사합니다. 같은 워커에서 관련 없는 ARTEX 관리 포트(8787)가 거절되는지도 확인한 뒤 임시 워커·프록시·네트워크를 제거합니다. **이 검사는 Ego 브라우저의 대상 승인이나 화면 동작까지 보장하지 않습니다.** 모델 호출이나 취약점 스캔은 실행하지 않습니다. ARTEX의 Compose 프로젝트명이 다르면 `verify -ArtexProject 프로젝트명`을 사용하세요.

ARTEX 코드와 이 테스트베드의 Compose·초기화·관리·연결 검사 코드는 같은 `artex-wordpress` GitHub 저장소에 있습니다. 새 체크아웃에서는 ARTEX의 기본 Docker 배포를 시작한 뒤 위의 `lab.ps1 start`, `connect`, `verify` 순서로 구성할 수 있습니다. `.env`, 계정 파일, 플러그인 ZIP, DB/파일 스냅샷과 생성된 실행 결과는 Git 및 ARTEX 이미지 빌드 컨텍스트에서 제외됩니다.

각 연구 시작 시 플러그인 버전을 고정하고 스냅샷을 만드세요. `manifest` 결과는 `runtime/manifest.json`에도 저장됩니다. 테스트 후 `restore baseline` 또는 `reset`으로 다음 플러그인을 위한 상태를 만들 수 있습니다. 플러그인 삭제만으로는 해당 플러그인이 만든 DB 테이블·설정이 모두 지워진다는 보장이 없으므로 깨끗한 비교에는 초기화를 사용합니다.

메일은 MU 플러그인이 Mailpit SMTP로 보냅니다. 비밀번호 재설정·가입 확인 메일을 실제 외부 수신자에게 보내지 않고 확인할 수 있습니다. PHP/WordPress 오류는 `lab.ps1 logs`와 `/var/www/html/wp-content/debug.log`에서 확인합니다. 직접 SMTP/외부 API를 쓰는 플러그인은 자체 설정을 Mailpit으로 바꿔야 합니다.

버전을 바꾸려면 비공개 `.env`의 `WP_LAB_IMAGE`와 `WP_LAB_CLI_IMAGE`에 호환되는 공식 이미지 참조를 지정한 후 `reset` 하세요. 웹/CLI의 PHP 버전을 맞추고, 재현용 이미지 digest를 기록하세요. 포트는 `WP_LAB_PORT`, `WP_LAB_MAIL_PORT`로 바꿀 수 있습니다.

참고: [공식 WordPress Docker 이미지](https://hub.docker.com/_/wordpress), [Mailpit Docker 문서](https://mailpit.axllent.org/docs/install/docker/).
