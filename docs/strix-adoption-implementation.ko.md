# Strix 비교 계획의 구현과 검증

이번 변경은 기존 ARTEX 엔진에 후보 종결 메타데이터, 재개 API, 결함 식별 정보, 코드 위치, 실행 프로필, SARIF 출력, 변경분 검사 어댑터, 수정 검증 도구, 반복 평가 실행기를 추가한다. 원래 비교와 선정 근거는 [반영 계획](strix-comparison-adoption-plan.ko.md)에 있다.

**후보 종결과 재개**

`record_coverage`에 선택적 `closure`를 추가했다. 후보 식별자, 실제 통제, 통제가 적용되는 표면과 HTTP 메서드, 작업 내 증거 참조, 미해결 사항과 재개 조건을 저장한다. 현재 원장과 이력에 JSONB로 함께 보존한다.

새 구조를 제출한 `ruled_out`은 통제의 구조적 요건과 표면·메서드 일치 여부를 검사한다. 참조 기록의 실제 작업 귀속은 기존 증거 검사로 확인한다. 이것은 통제의 의미를 자동 증명하는 기능은 아니다. 미해결 사항이 있는 항목은 원장의 gap에 남는다.

`ARTEX_CANDIDATE_CLOSURE=enforce`이면 구조적 근거 없이 제출한 `ruled_out`을 `needs_follow_up`으로 저장한다. 기본값은 기존 작업과의 호환을 유지하는 shadow 동작이다. 새 메타데이터가 없는 과거 기록을 일괄 변경하지 않는다. 운영 전후 성능 평가가 끝나지 않았으므로 전체 작업의 기본 판정을 강제로 전환하지 않았다.

인증된 운영자는 `POST /api/tasks/{id}/coverage/reopen`에 `{"condition":"credentials_available"}`를 보낼 수 있다. 해당 조건을 선언한 후보만 재개하며 조건을 한 번 소비한다. 이력은 남고, 확인된 취약점과 운영자가 면제한 frontier cell은 보존한다. 실행 중인 작업에는 planner hint를 보낸다. 끝난 작업을 자동으로 재실행하거나 인증 정보의 변경을 자동 추론하지 않는다.

**결함 식별 정보와 코드 위치**

`report_finding`의 선택적 `identity`는 `method`, `actor`, `entry_point`, `root_cause`, `sink`, `parameter`를 받는다. 구조가 완전한 경우 별도 버전의 지문을 계산하고, 서로 다른 identity가 의미 기반 중복 검사에서 다시 합쳐지는 것도 방지한다. 부분 identity는 자동 지문 병합에 쓰지 않는다. 이 메타데이터는 보고된 설명이며 소스 인덱스로 검증된 진실로 취급하지 않는다.

기존 보고의 지문은 유지한다. 같은 경로와 파라미터에서 HTTP 메서드가 서로 다른 경우 자동 병합을 막는다. WordPress의 `action` query 값도 라우팅 구별자로 보존한다. WordPress hook/REST 전용 추출기와 역할별 코퍼스는 원래 계획의 선택 단계로 남아 있다.

`code_locations`에는 저장소 상대 파일, 시작·끝 줄, 위치 역할을 기록한다. 경로 이동과 잘못된 줄 범위를 거부한다. identity와 코드 위치는 finding 상세·목록·내보내기에서 제공하며 SARIF가 실제 위치를 포함할 수 있게 한다. 위치가 없는 발견에 파일 정보를 만들어 넣지 않는다.

**실행 프로필과 CI**

`POST /api/tasks`의 `scan_mode`는 `quick`, `standard`, `deep`를 받는다. 서버와 DB 생성 경로에서 시간 상한을 각각 600, 3600, 14400초로 적용하고 저장한다. 더 짧은 명시적 제한은 보존한다. mode를 생략한 기존 작업에는 이 상한을 새로 적용하지 않는다. 이 값들은 초기 운영 기본값이며 성능 실험으로 최적화된 값은 아니다. 기존 토큰·비용·동시성 제어를 대체하지 않는다.

`scripts/ci/artex_ci.py`는 다음 흐름을 제공한다.

```bash
python scripts/ci/artex_ci.py prepare --repo . --base BASE_SHA --head HEAD --output benchmark-results/ci/scope.json
python scripts/ci/artex_ci.py scan --repo . --base BASE_SHA --source-path /workspace/source --company-id 1 --mode quick --output-dir benchmark-results/ci
python scripts/ci/artex_ci.py export --input benchmark-results/ci/result.json --output benchmark-results/ci/results.sarif --fail-on high
```

`ARTEX_TOKEN`과 `ARTEX_BASE`는 환경변수로 전달한다. 원격 API 인증에는 HTTPS를 사용한다. API 리다이렉트를 따르지 않는다. `--source-path`는 worker에서 접근 가능한 고정 checkout을 지정한다. 이 도구는 소스를 업로드하거나 checkout을 배포하지 않는다. worker에 소스가 없는 경우 검사 요청 자체로 해당 전제조건을 충족시키지는 못한다.

Git에서 base/head/merge-base SHA와 변경 파일, diff를 계산하고 artifact에 고정한다. diff가 한도를 넘으면 일부만 검사한 결과를 전체 완료로 표시하지 않고 종료한다. client가 만든 변경 자료는 작업 목표 안에서 비신뢰 데이터로 표시하며, worker에 HEAD 확인과 변경된 동작·관련 helper·영향받는 호출자 검토를 지시한다. 서버가 원격 저장소를 별도로 checkout해 변경 자료를 다시 계산하는 기능은 포함하지 않는다.

종료 코드는 `0`이 정상 완료, `1`이 정책 임계값 이상인 검증된 미해결 취약점, `2`가 중단·불완료·오류다. 완료 판정에는 서버 coverage ledger의 completeness와 gap도 반영한다. findings는 페이지를 모두 읽고, 오래된 evidence version의 보고는 검증 결과로 사용하지 않는다.

SARIF는 API의 `/api/exploration/findings/export?scope=filtered&format=sarif`와 findings 화면에서도 선택할 수 있다. 일반 findings 내보내기는 발견 목록만 표현하며 전체 검사가 완료됐다는 실행 상태를 만들어 넣지 않는다. CI 어댑터의 SARIF에는 실제 작업 완료 상태를 추가한다.

수동 실행용 GitHub Actions 예제는 `scripts/ci/artex-review.yml.example`에 있다. 실제 endpoint, company scope, worker source checkout을 연결한 다음 사용할 수 있다. 이번 변경으로 외부 서비스 연결이나 자동 검사 배포를 수행하지 않았다.

**수정 검증**

```bash
python scripts/ci/artex_ci.py verify-fix --repo . --base BASE_SHA --patch fix.patch \
  --reproduce-command '["python3","tests/reproduce.py"]' \
  --regression-command '["python3","tests/normal_workflows.py"]' \
  --output benchmark-results/fix-verification.json
```

별도 임시 Git worktree에서 패치 적용 가능성, 수정 전 재현, 수정 전 정상 동작, 수정 후 재현과 정상 동작을 검사하고 원래 checkout은 유지한다. 재현 명령은 취약 동작이 확인되면 `0`, 더 이상 재현되지 않으면 `1`을 반환하는 테스트여야 한다. 다른 오류와 timeout은 미확정으로 처리한다. 정상 기능과 관련 형제 경로 검사는 regression 명령의 테스트 묶음에 포함한다.

기준 커밋과 patch hash, 각 검사의 종료 코드와 출력 hash를 artifact에 저장한다. 검사 중 기준 HEAD나 patch가 바뀌면 결과를 stale로 처리한다. `verified_fixed`는 제공한 테스트 계약을 통과했다는 뜻이며 보안 불변식 자체를 자동 증명하지 않는다. 이 artifact만으로 서버 finding을 fixed로 바꾸지 않는다. 서버의 기존 재검증 절차를 유지하며 자동 수정 PR이나 자동 병합도 수행하지 않는다.

**반복 평가**

`scripts/benchmark/experiment.py`는 기존 benchmark 명령을 조건별로 반복하고 seed에 따라 실행 순서를 섞는다. 조건 JSON은 이름과 명령 argv 배열의 대응이다. 명령에는 `{run_id}`, `{output_dir}`를 사용할 수 있다.

```bash
python scripts/benchmark/experiment.py --conditions conditions.json --repeats 3 --seed 42 --output-dir benchmark-results/comparison-001
```

출력 manifest에는 제품 커밋, tracked 변경 여부, 조건 hash, Python/OS, 각 trial과 실패·timeout, 소요 시간을 남긴다. 실패한 실행도 삭제하지 않는다. 각 조건에는 기존 runner의 모델, corpus, 대상 버전과 예산 인수를 명시하고 모델과 판정 모델의 독립성은 기존 runner 규칙으로 유지한다. raw runner 결과와 실험 manifest를 함께 보관해야 한다. 예제 테스트 명령의 성공을 취약점 발견률로 해석하지 않는다.

이 환경에서는 모델 API 설정이 없어 실제 LLM 기반 전후 발견률·비용 비교를 실행하지 않았다. Docker PostgreSQL을 사용하는 DB·증거 통합 검사와 오프라인 회귀 검사를 수행한다. 최종 실행 결과와 범위는 커밋 시점의 작업 보고에 기록한다.

?? ?? ?? ??? ???? ??? ??? [?? ??](strix-adoption-validation.ko.md)? ???.
