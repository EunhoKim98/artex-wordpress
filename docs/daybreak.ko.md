# Daybreak 설정과 검증

## 설정

1. `/system/llm/`의 **연결 인증**에서 개인 ChatGPT 계정을 연결하고 사용할 모델을 등록한다. API 키를 쓰는 경우에는 해당 API 프로젝트의 권한이 적용된다.
2. **모델 프로필 → 편집 → 고급 설정 → Daybreak 접근 등급**에서 승인받은 등급을 선택한다. 기본값은 요청 필드를 생략하며, Standard는 일반 접근을 명시한다.
3. 연결 테스트로 **요청 등급 / 실제 적용 등급**을 확인하고 저장한다. 저장된 값은 해당 프로필을 사용하는 대화·에이전트·Task에 전달된다. 기존 Task가 별도 프로필을 지정했다면 그 프로필도 확인해야 한다.

Blue를 선택하면 요청에 `{"access_programs":{"cyber":"daybreak_blue"}}`가 포함된다. 선택 자체가 계정 권한을 부여하지는 않는다. OAuth는 이 필드만 추가로 허용하고 인증 정보·공식 주소·도구·입력·`stream:true`·`store:false` 규칙을 유지한다. Responses의 기존 추가 JSON 설정은 보존한다.

## 모델과 계정

2027-01-02 확인한 [공식 적용 기준](https://developers.openai.com/api/docs/guides/daybreak)에 따르면 `gpt-6-sol` 등은 Blue 적용 대상이며 `gpt-6.1-sol` 등 일부 모델에서 거절 완화를 사용하려면 Red 승인이 필요하다. 계정 모델 목록은 모델 사용 가능성을 나타내며 Daybreak 승인 증명은 아니다. 모델별 기준은 변경될 수 있으므로 공식 문서를 확인한다.

개인 ChatGPT의 Blue 승인과 API 프로젝트의 승인은 별개다. 개인 계정의 승인 상태는 [ChatGPT Cyber](https://chatgpt.com/cyber)에서 확인한다. 승인된 계정을 연결했는데도 실제 적용값이 `standard`이면 사용 계정·선택한 워크스페이스·모델·연결 방식의 지원 여부를 확인한다. 토큰·클라이언트 ID 교체나 다른 계정 자격 증명 가져오기로 우회하지 않는다. [공식 문제 해결 안내](https://help.openai.com/en/articles/20001259-daybreak-trusted-access-troubleshooting)를 참고한다.

## 연결 테스트 해석

| 결과 | 의미 |
| --- | --- |
| 연결 성공, Blue 적용 확인 | 완료 응답의 `access_programs.cyber`가 `daybreak_blue`이며 요청과 일치 |
| 연결 성공, Daybreak 미적용 또는 요청 등급 불일치 | 일반 응답은 받았지만 요청한 등급과 실제 등급이 다름. `standard`는 Blue 적용 성공이 아님 |
| Daybreak 적용 미확인 | 완료 응답이나 적용 메타데이터가 없거나 해석할 수 없음. 비활성화로 단정하지 않음 |
| 연결 실패 | 인증·모델·네트워크·정책 오류 등을 확인. Daybreak 설정으로 모든 요청이 허용되지는 않음 |

최종 HTTP 시도의 완료 응답만 판단한다. 스트리밍 도중의 `response.created`, 불완전 응답, 이전 재시도의 메타데이터로 성공을 표시하지 않는다. 연결 테스트는 도구 없는 짧은 응답만 확인하며 취약점 연구 작업을 재실행하지 않는다.

## 참고 저장소와 변경 이유

[EunhoKim98/artex-cs](https://github.com/EunhoKim98/artex-cs/tree/d9162160c9e6a3f22e6fc585123367c91a80fdeb)의 `CODEX_PLAN_MIGRATION.md`와 OAuth 전송 코드를 대조했다. 문서에는 동일한 공개 OAuth Responses 경로에서 `daybreak_blue`가 응답에 확인된 과거 기록이 있다. 해당 기록은 당시 계정·환경의 결과이며 현재 계정의 적용을 보증하지 않는다. 참고 저장소의 현행 코드가 등급을 강제로 부여하는 방식도 아니다.

ARTEX는 OAuth 프로필의 추가 설정을 저장·테스트 경로에서 거부하거나 프런트엔드에서 비우고 있었다. 또한 저장된 OAuth 프로필을 다시 편집하면 형식을 Anthropic으로 잘못 복원해 OAuth 설정이 보이지 않는 문제가 있었다. 이를 수정하고 명시적인 등급 선택과 완료 응답 검증을 추가했다. 기존 모델 ID를 임의의 `-daybreak` 별칭으로 바꾸지 않는다.

검증에는 OAuth 모의 TLS 서버의 실제 전송 검사, PostgreSQL 저장·유지·해제·잘못된 입력 거부, 응답 등급 판정, 프런트엔드 설정·등록 회귀 검사를 사용한다. 실제 배포 검증 결과는 아래에 기록한다.

## 2027-01-02 배포 검증

| 검사 | 결과 |
| --- | --- |
| 수정 전 재현 | OAuth 추가 설정 요청이 400으로 거부됨. 저장된 OAuth 프로필을 편집할 때 Anthropic으로 복원되는 오류도 테스트·실제 화면에서 확인 |
| Go 회귀 검사 | OAuth 전송·인증·완료 처리, Daybreak 입력 검증·최종 응답 판정, 기존 Responses 동작 통과 |
| PostgreSQL | 분리된 테스트 DB에서 OAuth 등급 저장·생략 시 유지·해제·부적합 값 거부 및 기존 경로별 설정 보존 검사 통과. 건너뛴 항목 없음 |
| 프런트엔드 | 관련 테스트 32개 및 TypeScript 검사 통과. 변경 파일의 Biome 오류 없음(기존 페이지 경고 2건) |
| 빌드·배포 | Docker 프런트엔드·Go 재빌드와 Compose 재기동 성공, ARTEX·runner·PostgreSQL 정상 상태 |
| 실제 API | `gpt-6-sol`, Blue 요청, `ok:true`, `reply:OK`, 완료 응답의 실제 적용값은 **standard** |
| 실제 화면 | Ego Lite에서 OAuth 형식 복원·Daybreak 선택·저장 성공. 연결 인증 탭의 저장된 모델 테스트가 **요청: daybreak_blue / 실제: standard** 표시 |
| 저장 설정 | 기존 활성 `chatgpt` OAuth 프로필을 `gpt-6-sol` + `daybreak_blue` 요청으로 변경. 별도 API 키 프로필은 유지 |

요청 전달·저장·표시는 수정되었지만 **현재 ARTEX OAuth 연결의 Blue 적용은 확인되지 않았다**. 이 결과만으로 사용자의 개인 계정 승인 여부나 모든 OAuth 클라이언트의 지원 여부를 단정할 수는 없다. 아래 후속 검사에서 공식 Codex 로그인 경로의 Blue 가용성을 확인했으므로, 조사 대상은 ARTEX 연결 경로의 권한 전달 차이다. 바운티 연구 요청을 반복 실행하거나 실제 취약점 탐색 성공을 주장하지 않는다.

지원 문의 시에는 아래와 같은 최소 재현 정보만 제공할 수 있다. 이 문서는 문의 초안이며 외부로 전송하지 않았다.

> 개인 Daybreak Blue 승인을 받은 계정을 공개 ChatGPT OAuth 방식으로 연결했습니다. 2027-01-02 `POST https://api.openai.com/v1/responses`에 `model:gpt-6-sol`, `access_programs.cyber:daybreak_blue`, `stream:true`, `store:false`를 지정한 짧은 연결 테스트는 완료되었으나 응답의 적용값이 `standard`입니다. 공식 Codex 로그인에서는 같은 모델의 `availableAccessPrograms.cyber`에 `daybreakBlue`가 있고 `daybreakAvailability`는 `available`입니다. ARTEX의 동적 OAuth 클라이언트 경로에서의 Daybreak 지원·권한 전달 차이를 확인 부탁드립니다.

토큰, API 키, 클라이언트 등록 비밀, 민감한 연구 프롬프트는 문서·Git·지원 문의에 포함하지 않는다.

## 이후 채팅 실패 디버깅

같은 날 `/chat`의 최근 실패 기록을 확인한 결과, 실제 오류는 OpenAI의 `This content was flagged for possible cybersecurity risk`였다. 활성 OAuth 모델·저장된 Blue 요청값·에이전트의 모델 지정 여부를 확인했고, 일반 대화 성공 기록도 존재했다. 저장된 프로필의 도구 없는 연결 테스트는 다시 `OK`와 실제 적용값 `standard`를 반환했다. 이는 네트워크 연결 실패를 고치는 작업과 구분해야 하는 제공자 정책·권한 문제다.

상태 코드가 생략된 Responses 오류를 네트워크 장애처럼 취급하던 분류를 수정했다. `cyber_policy`와 알려진 Daybreak 접근 오류·동일한 정책 메시지는 `provider_policy_block`으로 안내한다. 같은 요청의 재전송, 작업 전체 재실행, Task 프로필 체인 이동, 풀의 대체 모델 전환을 중단하고 제공자 가용성 점수도 변경하지 않는다. 원문 오류를 함께 보존하고 LLM 설정에서 요청/실제 등급을 확인하도록 안내한다. 기존에 저장된 오류 기록은 과거 실행의 원문을 유지한다.

회귀 검사에서는 오류 분류·원문 보존·가용성 점수 유지와 스트리밍/비스트리밍 재시도 중단을 확인했다. Task 호출을 명시적으로 세 번 실행해도 제공자 요청은 세 번뿐이고 프로필 체인 이동은 없었다. 분리된 PostgreSQL과 모의 TLS 서버에서 저장된 프로필, 전역 모델, Auto 대화, 모델을 지정한 Auto 대화의 네 경로가 모두 `daybreak_blue`를 전달하는 것도 확인했다. 관련 Go 검사와 DB 통합 검사는 모두 통과했으며 DB 검사에서 건너뛴 항목은 없었다. 이 검사는 외부 취약점 연구 요청을 재실행하지 않는다.

수정본 Docker 이미지를 재빌드·재기동한 뒤 인증된 `/api/health`, `/api/ready`와 활성 모델 설정을 확인했다. ARTEX와 PostgreSQL·runner·WordPress 테스트베드가 정상 실행 중이며, 저장된 OAuth 프로필의 짧은 연결 테스트는 `OK`, 요청 `daybreak_blue`, 실제 `standard`, `confirmed:false`를 반환했다.

이 수정은 거절 처리의 오류를 해결하며 **OpenAI의 정책 차단 자체를 해제하지 않는다**. Daybreak 권한이나 정책 결정을 바꾸기 위해 프롬프트·자격 증명·클라이언트 신원을 변경하거나 다른 모델로 우회하지 않는다. ARTEX의 OAuth 연결 경로와 공식 Codex 로그인 경로 사이의 차이는 아직 해결되지 않았다.

## Codex 세션과 ARTEX 연결의 구분

사용자가 현재 Codex 세션에서는 Daybreak가 활성화되어 있다고 알려 준 뒤, 설치된 공식 Codex CLI 0.180.0의 읽기 전용 `account/read`와 `model/list`를 확인했다. 인증 방식은 ChatGPT이며 `gpt-6-sol`과 `gpt-5.6-sol` 모두 `availableAccessPrograms.cyber: ["standard", "daybreakBlue"]`, `daybreakAvailability: "available"`을 반환했다. 이는 Codex 로그인에서 Blue를 사용할 수 있다는 증거다. 이 검사로 현재 대화 턴의 적용 상태를 직접 조회한 것은 아니다.

ARTEX의 기존 grant로 공식 Responses 엔드포인트에 도구 없는 짧은 요청을 직접 보내는 검사도 실시했다. ARTEX SDK와 응답 해석 코드를 거치지 않은 `response.completed`에서도 요청은 `daybreak_blue`, 실제 반환값은 `standard`였다. 따라서 이 결과는 ARTEX 화면 표시만의 오류가 아니며, 계정의 Blue 미승인 증거도 아니다.

공식 Codex 로그인과 ARTEX의 별도 동적 클라이언트 OAuth 등록은 서로 다른 연결이다. [공식 Codex Daybreak 연동 문서](https://help.openai.com/en/articles/20001607-using-daybreak-in-codex-cli)는 app-server에서 모델의 허용 프로그램을 읽고 턴별 `cyberAccessProgram`을 지정하는 방법을 설명한다. 현재 ARTEX는 그 경로를 사용하지 않고 자체 grant로 Responses를 직접 호출한다. 참고 저장소의 Codex 엔진 브리지도 기존 ARTEX OAuth 제공자를 경유하므로, 이름만 Codex 엔진으로 바꾸면 해결된다고 볼 수 없다. 이번 후속 검사에서는 로그인·토큰·모델·실행 엔진을 바꾸지 않았다.
