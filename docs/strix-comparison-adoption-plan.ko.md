# Strix 비교와 ARTEX 반영 계획

2026-12-30에 공개 소스와 현재 작업 트리를 비교했다. 이 문서는 구현 전 계획이며 성능 측정 결과를 포함하지 않는다.

비교 기준은 ARTEX `96d1bca4971a88d61b3b7fe9e1df395e0f07eaa3`, Strix `0477eb6ddb73f99919953f5784063da18a910fef`다. Strix의 공개 코드를 읽었으며 대상 애플리케이션에 대한 스캔이나 두 제품의 실험은 실행하지 않았다. Strix Cloud의 홍보 기능을 오픈소스 구현 기능으로 간주하지 않았다.

성과는 재현 가능한 고유 취약점의 발견률, 잘못된 보고의 비율, 검증된 결과당 비용, 결과까지 걸리는 시간, 수정 후 정상 기능 보존으로 정의한다. 일정은 개발자 1명이 구현하고 별도 리뷰를 받을 수 있다는 가정의 추정치다. 저장소 이름만으로 WordPress 전용 제품을 확정하지 않았으며 WordPress 확장은 선택 단계로 분리했다.

**추천 방향**

기존 탐색 그래프와 증거 검증 체계를 유지하면서 후보의 조기 기각과 과도한 중복 병합을 먼저 줄인다. 이후 변경분 검사와 수정 검증을 연결한다. 각 단계의 채택 여부는 같은 조건의 반복 평가로 결정한다.

| 순서 | 작업 | 기대되는 변화 | 상대 비용 |
|---|---|---|---|
| P0 | 기존 평가 도구로 기준선과 실패 유형 확보 | 실제 병목과 개선 효과를 구분 | 낮음 |
| P1-A | 근거를 갖춘 후보 종결과 재개 | 증거 부족 후보가 안전 판정으로 사라지는 사례 감소 | 중간 |
| P1-B | 개별 결함을 보존하는 중복 판정 | 같은 URL의 다른 결함이 합쳐지는 위험 감소 | 중간 |
| P2 | PR 변경분 검사, 실행 프로필, SARIF | 제한된 예산을 변경 영향 범위에 집중 | 중상 |
| P3 | 코드 위치와 수정 검증 결과의 구조화 | 발견된 문제를 정상 기능을 보존하는 수정으로 연결 | 높음 |
| 선택 | WordPress 표면 추출과 역할별 회귀 평가 | WordPress를 주요 대상으로 삼을 때 프레임워크 사각지대 감소 | 중상 |

**현재 ARTEX에 이미 있는 것**

| 영역 | 확인한 ARTEX 구현 | 판단 |
|---|---|---|
| 커버리지 원장 | `db/coverage_ledger.go`, `agent/coverage_ledger.go`, `agent/coverage_proof.go` | 이미 구현돼 있다. `db/coverage_ledger.go`에는 Strix를 모델로 삼았다는 주석도 있다. 동일한 원장을 새로 만들 필요가 없다. |
| 기계 관측과 에이전트 진술 | 위 원장의 `FindingsByClass`, `Completeness`, `Proven`, 증거 출처 검사 | 이미 구분한다. 부족한 부분은 위험별 종결 근거를 더 구체적으로 검증하는 것이다. |
| 독립 재검증 | `server/clean_room.go`, `server/clean_room_replay.go`, `agent/retester.go`, `docs/clean-room-retest.md` | 이미 구현돼 있다. clean-room은 기본 비활성이므로 새 기능 개발에 앞서 활성화 전후의 품질과 비용을 비교할 가치가 있다. |
| 지연 스킬 로딩 | `agent/deferred.go`, `agent/assembly.go` | 스킬 인덱스, 지연 도구, 재개 시 잠금 해제를 갖췄다. `load_skill`의 신규 도입은 우선순위가 낮다. |
| 소스 기반 표면 분석 | `sourceintel/`, `skills/greybox-source/`, `codegraph/` | 이미 정적 후보와 커버리지 연결을 지원한다. 근접 호출 경로와 개별 인스턴스 보존을 보강한다. |
| 중복 판정 | `agent/finding_fingerprint.go`, 기존 LLM triage | 결정적 지문과 의미 판정이 이미 있다. 지문에 포함되지 않는 결함 차원을 보강한다. |
| 반복 평가 | `scripts/benchmark/run_bench.py`, `compare_runs.py`, `telemetry.py`, `scripts/xbow_bench.py` | 기존 도구를 확장한다. 별도 평가 시스템은 만들지 않는다. |
| PR 검토 | `docs/ai-pr-review-technology.md` | 관련 설계가 존재한다. 이번 검색에서는 변경분 실행 계약과 SARIF 출력의 제품 구현을 확인하지 못했다. 기존 설계를 통합하고 구현 착수 시 경로를 재확인한다. |

Strix 역시 에이전트 진술과 기계 관측을 구분하는 [커버리지 보고](https://github.com/usestrix/strix/blob/0477eb6ddb73f99919953f5784063da18a910fef/strix/report/coverage.py)를 갖췄다. 이 영역은 ARTEX의 추가 도입 항목으로 계산하지 않는다.

**P0를 통해 비교 가능한 기준선을 만든다**

기존 benchmark runner와 telemetry, compare_runs를 사용한다. 먼저 실행 환경과 모델 접근성을 확인하고, 아래 항목을 실험 manifest에 고정한다.

- 제품 커밋, 모델 식별자와 제공자, 설정, 도구 이미지 digest, 대상 커밋 또는 이미지, 인증 역할, 실행 프로필을 기록한다.
- 동일한 모델, 시간 제한, 비용 제한, 동시 실행 수, 네트워크 조건으로 비교한다. 비용 계산이 제공되지 않으면 토큰량과 실제 청구 가능 비용을 구분한다.
- 블랙박스, 소스 제공 검사, PR 변경분 검사, 수정 검증을 별도 집계한다. 목표 정답과 예상 플래그를 에이전트에게 제공하지 않는다.
- 최소 예비 평가로 대표 사례 12개를 각 3회 실행한다. 여기서는 실행 오류와 실패 분포를 확인하며 근소한 성능 차이를 확정하지 않는다.
- 정식 평가는 취약/안전/증거 부족 사례를 포함한 사례 30개 이상에서 각 3회로 시작한다. 경계 사례의 불확실성이 크면 반복 수를 늘린다. 실행 순서를 섞고 매번 대상 상태를 초기화한다.
- 이미 지원하는 Juice Shop, Drost, XBOW 형식과 자체 소스 fixture를 재사용한다. 알려진 정답이 없는 추가 발견은 검증 전까지 오탐으로 단정하지 않는다.

주요 지표는 `재현한 고유 정답 결함 / 전체 정답 결함`, 검증된 보고 중 오탐 비율, 고유 정답 1개당 비용, 첫 검증 결과까지의 시간, P50/P95 완료 시간이다. 보조 지표로 잘못된 후보 종결, 잘못된 중복 병합, 미완료 비율, 도구 오류, 검증 단계 이탈을 기록한다. 예산으로 중단된 실행도 분모에 포함한다. 시간 초과는 별도 중도절단 결과로 표시한다.

Strix의 [벤치마크 문서](https://github.com/usestrix/strix/blob/0477eb6ddb73f99919953f5784063da18a910fef/benchmarks/README.md)는 v0.4.0의 XBOW 100/104 성공을 보고한다. 버전과 실행 조건이 다르므로 현재 ARTEX 대비 우위나 예상 향상률로 사용하지 않는다. 이번 선정은 코드에서 관찰한 개선 가설이다.

완료 조건은 고정 manifest, 원시 결과, 지표별 분모, 실패 분류, 기존 기능 활성화 여부가 함께 저장되고 동일 입력으로 다시 실행할 수 있는 것이다. clean-room 활성화 실험도 같은 틀로 수행한다.

**P1-A에서 후보를 기각하는 근거와 다시 여는 조건을 남긴다**

Strix의 [counterevidence](https://github.com/usestrix/strix/blob/0477eb6ddb73f99919953f5784063da18a910fef/strix/skills/analysis/counterevidence.md)는 확인, 구체적 통제에 의한 기각, 증거 부족을 구별한다. ARTEX에는 대응하는 coverage outcome이 이미 있으므로 enum을 복제하지 않는다.

현재 `proveCoverage`는 인용된 기록의 작업, 표면, HTTP 메서드 일치를 확인한다. 그러나 그 일치만으로 특정 위험을 막는 통제가 확인된 것은 아니다. 예를 들어 접근 기록의 존재와 해당 경로의 소유권 검사 실행은 다른 사실이다. 이 차이를 코드 수준에서 보완한다. 실제 누락 빈도는 P0에서 확인한다.

예정 변경은 다음과 같다.

1. 기존 coverage entry와 후보 fact에 `candidate_id`, 통제 위치 또는 관측 행동, 적용 경로, 증거 참조, `proof_gap`, 재개 조건을 추가한다. 큰 증거 본문은 기존 저장소를 참조하며 500자 텍스트 필드에 모두 넣지 않는다.
2. `ruled_out`은 특정 통제와 그 통제가 해당 경로에서 적용된 근거를 요구한다. `no_issue_found`는 실제 수행한 검사의 범위를 명시한다. 검사 하나를 실행했다고 위험 전체가 해소된 것으로 처리하지 않는다.
3. 부족한 근거는 `needs_follow_up`으로 남긴다. 시간 초과, 인증 실패, 빌드 실패는 안전 판정이 되지 않는다. 이 항목은 완료 보고와 재개 입력에 함께 나타난다.
4. 자격 증명 갱신, 대상 배포 변경, 새 소스 또는 도구 가용성처럼 기록된 조건이 달라지면 관련 후보를 재개한다. 같은 조건의 무한 재시도는 방지한다.
5. 기존 기록은 원형을 보존하고 새 기준 충족 여부를 별도 표시한다. 과거 결과를 일괄 안전 판정하거나 삭제하지 않는다.

주요 변경 지점은 `agent/coverage_input.go`, `agent/coverage_ledger.go`의 `recordCoverageSchema`, `agent/coverage_proof.go`, `db/coverage_ledger.go`, planner frontier, 종료 보고와 관련 UI다. 새 데이터는 additive migration으로 추가한다.

필수 fixture는 안전한 공용 경로와 보호되지 않은 형제 경로, 다른 HTTP 메서드의 통제, 인증 실패, 빌드 실패, 정상 응답만 있는 경우, 유효한 통제 증거, 중단 후 재개다. 다른 경로의 통제로 후보를 종결하는 사례가 0건이어야 하며, 예산 종료 후보가 재개 목록에 남아야 한다.

먼저 shadow 모드로 기존 판정과 새 판정을 함께 기록한다. 검증 결과를 확인한 다음 새 작업에만 적용한다. rollback은 새 종결 정책을 비활성화하는 방식으로 수행하고 수집된 근거는 보존한다.

**P1-B에서 서로 다른 결함을 보존한다**

Strix의 [source-aware discovery](https://github.com/usestrix/strix/blob/0477eb6ddb73f99919953f5784063da18a910fef/strix/skills/analysis/source_aware_discovery.md)는 호출 지점, 진입점, 통제, sink를 구별하고 형제 경로를 따로 검토하도록 한다. [dedupe 구현](https://github.com/usestrix/strix/blob/0477eb6ddb73f99919953f5784063da18a910fef/strix/report/dedupe.py)은 근본 원인과 수정 지점도 비교하도록 지시한다.

현재 ARTEX 지문은 취약점 클래스, 자산, 경로와 파라미터를 중심으로 구성된다. 메서드, 호출 지점, 실패한 통제, 인증 역할을 명시적으로 포함하지 않는다. 서로 다른 결함이 같은 지문을 가질 가능성이 있으므로 회귀 fixture로 확인하고 개선한다. 현재 운영에서 오병합이 발생했다고 확정한 것은 아니다.

예정 변경은 다음과 같다.

1. 소스 분석 후보에 진입점, 실패한 통제, sink, 호출 위치를 연결한다. 서버가 확인한 코드 인덱스와 증거 참조를 사용하고 모델이 만든 식별자를 그대로 신뢰하지 않는다.
2. 새 지문 버전에 취약점 클래스, 정규화된 자산, 메서드, 경로, 파라미터, 관련 역할 경계, 확인된 근본 원인 식별자를 반영한다. 줄 번호만으로 정체성을 결정하지 않는다.
3. 구조적 구별 근거가 부족하면 중복 후보로 표시하되 자동 병합을 보류한다. 동일성 판단에 사용한 근거를 저장한다.
4. 하나의 공용 수정으로 해결되는 결함은 그룹화하되 영향받는 개별 위치와 재현 근거를 보존한다. 취약점 그룹 수와 영향 위치 수를 따로 집계한다.
5. 기존 지문은 즉시 재작성하지 않는다. 새 지문을 함께 계산해 비교하고 버전 간 대응표를 둔다. 프레임워크 고유 라우팅 값은 단순한 입력값으로 제거하지 않는다.

주요 변경 지점은 `sourceintel/types.go`, `sourceintel/calls.go`, `sourceintel/dataflow.go`, `sourceintel/leads.go`, `agent/finding_fingerprint.go`, `agent/tools.go`의 중복 처리, `agent/finding_recorder.go`, finding DB 모델과 그룹 UI다.

필수 fixture는 같은 URL의 GET/POST, 같은 파라미터의 다른 sink, 같은 클래스의 서로 다른 권한 경계, 다른 파라미터, 같은 결함의 다른 표현, 공용 통제에 연결된 여러 호출 지점이다. 새 fixture에서 잘못된 병합은 0건이어야 하고 기존 동일 결함 fixture의 중복 억제도 유지해야 한다. shadow 비교 후 기능 플래그로 전환한다.

**P2에서 변경분을 검사하는 제품 흐름을 만든다**

Strix에는 [CLI의 quick/standard/deep, diff/full/auto, 예산과 fail-on 옵션](https://github.com/usestrix/strix/blob/0477eb6ddb73f99919953f5784063da18a910fef/strix/interface/cli_args.py)과 [SARIF 출력](https://github.com/usestrix/strix/blob/0477eb6ddb73f99919953f5784063da18a910fef/strix/report/sarif.py)이 있다. ARTEX의 기존 PR 분석 설계를 활용해 실행과 결과 전달을 연결한다.

1. task에 base/head SHA, 변경 파일과 hunk, 검사 범위, 실행 프로필을 저장한다. 메타데이터는 서버가 Git에서 계산한다. PR 설명은 검사 지시로 신뢰하지 않는다.
2. 변경된 함수에서 호출하는 공용 helper와 영향을 받는 호출자를 확인한다. 변경으로 새로 도달 가능해진 기존 결함도 포함한다. 영향 범위를 벗어난 기존 결함은 PR 신규 결함과 구분한다.
3. quick/standard/deep를 서버가 적용하는 실행 예산과 검사 단계로 정의한다. 기존 token/time/concurrency budget을 재사용한다. 구체적인 기본값은 P0 측정 후 정하며 모든 값은 작업 결과에 남긴다.
4. 서버 API를 사용하는 headless 어댑터부터 만든다. 별도 검사 엔진은 만들지 않는다. SARIF 2.1.0과 JSON 요약, 고유 fingerprint, 정확한 코드 위치를 출력한다.
5. 정상 완료, 임계값 이상 검증 결과, 실행 실패, 부분 완료를 분리한다. 예산 종료나 인프라 오류를 취약점 0건의 성공 실행으로 처리하지 않는다.
6. GitHub Actions 예제를 추가하고 artifact 출력부터 시작한다. 이후 check-run 연동을 추가한다. 외부 PR의 코드를 실행하는 단계와 저장소에 결과를 쓰는 권한을 분리한다.

예정 추가 경로는 `scripts/ci/`, `report/sarif.go`, 필요한 task migration과 API다. `sourceintel/`, `codegraph/`, 기존 admission/budget 코드를 확장한다.

검증은 변경된 helper의 영향 전파, 삭제된 통제, 파일 rename/delete, base SHA 부재, 변경과 무관한 기존 결함, 취소 후 재시작, SARIF 경로와 fingerprint 안정성을 포함한다. 한 번에 하나의 head SHA 결과만 유효하게 게시한다. quick의 발견률과 비용은 full 기준선에 비춰 함께 보고한다.

**P3에서 수정 제안의 검증 상태를 구조화한다**

Strix의 [fix verification 지침](https://github.com/usestrix/strix/blob/0477eb6ddb73f99919953f5784063da18a910fef/strix/skills/analysis/fix_verification.md)은 안전 조건, 정상 호출자, 형제 경로와 회귀 검증을 함께 확인하도록 한다. [reporting 도구](https://github.com/usestrix/strix/blob/0477eb6ddb73f99919953f5784063da18a910fef/strix/tools/reporting/tool.py)는 코드 위치와 수정 전후, 수정 검증 메타데이터를 지원한다. 지침이나 필드의 존재만으로 모든 패치가 자동 검증된다고 해석하지 않는다.

ARTEX의 finding/retest와 evidence version을 확장한다. 수정 후보마다 base SHA, patch hash, 코드 위치, 지켜야 할 안전 조건, 검증 실행 ID, 정상 기능 결과를 저장한다. 기존 `fixed` 판정과 clean-room의 `reproduced/inconclusive` 의미를 재사용한다.

분리된 작업 트리에서 수정 전 재현, 패치 적용, 수정 후 동일 조건 재검증, 정상 동작 회귀, 관련 형제 경로 검사를 수행한다. 테스트가 생략되거나 환경을 재현하지 못하면 미검증 제안으로 남긴다. base SHA나 증거 버전이 바뀌면 검증 결과를 stale로 표시한다. 초기 범위는 패치 artifact와 검증 결과이며 자동 병합은 포함하지 않는다.

예정 변경 지점은 finding DB 모델, `db/finding_retests.go`, `server/finding_retests.go`, `agent/retester.go`, report exporter다. 패치 경로 제한, 충돌, 정상 호출자 파손, 일부 형제 경로 미수정, 이미 수정된 기준 버전을 검증한다. 성공 조건은 검증 완료로 표시한 모든 패치에 전후 결과와 정상 회귀 근거가 존재하는 것이다.

**WordPress를 주요 대상으로 정하면 선택 단계를 앞당긴다**

현재 PHP route 추출은 `sourceintel/extract.go`의 `Route::...` 계열을 중심으로 한다. 이번 검색에서 `register_rest_route`, `wp_ajax_*` 전용 추출을 확인하지 못했다. 이는 WordPress 전용 기능을 반영할 구체적인 후보 지점이다. Strix가 WordPress에서 더 잘 동작한다는 측정 결과는 없다. 프레임워크별 방법론을 ARTEX에 맞게 적용하는 추가 제안이다.

WordPress hook/REST 등록을 별도 adapter로 추출하고 callback, HTTP 메서드, 인증 역할, 통제 근거를 기존 source surface에 연결한다. 동적으로 구성돼 확정할 수 없는 hook은 미해결로 남긴다. 같은 `admin-ajax.php`의 서로 다른 action을 지문과 커버리지에서 구별한다. 관련 통제의 존재와 실제 적용 여부를 분리해서 기록한다.

회귀 코퍼스에는 자체 제작한 취약/안전 플러그인 쌍, 역할별 정상 동작, 여러 action과 callback 등록 방식, 업데이트 전후를 포함한다. 역할별 접근과 정상 기능 보존을 평가하며 외부 사이트를 평가 대상으로 사용하지 않는다. 범용 성능과 WordPress 성능은 별도 지표로 유지한다.

**실행 순서와 완료 판정**

| 예상 구간 | 산출물 | 선행 조건 |
|---|---|---|
| 1~3일 | 기준 manifest, 예비 결과, 실패 분포, clean-room 활성화 비교 | 모델과 로컬 평가 환경 가용 |
| 4~8일 | P1-A 구조화 종결, 보류/재개, shadow 결과 | P0와 additive DB 설계 |
| 9~13일 | P1-B 후보 위치와 새 지문, 충돌 회귀 결과 | P0, 기존 중복 fixture |
| 14~20일 | P2 변경분 task, 실행 프로필, headless/SARIF, CI 예제 | P1의 판정과 식별 계약 |
| 21~28일 | P3 패치 artifact와 수정 검증 | 코드 위치, evidence version, retest 연결 |
| 별도 4~7일 | WordPress adapter와 전용 코퍼스 | WordPress 제품 우선순위 확정 |

구현 PR은 평가 fixture, 스키마/읽기 호환, shadow 판정, 실제 적용, UI/문서 순서로 작게 나눈다. 위 일정에는 평가 실행 대기나 대상 빌드 장애에 따른 변동이 있다. 팀 규모와 실측 병목에 따라 순서를 조정한다.

첫 적용의 공통 완료 기준은 회귀 fixture 통과, 기존 증거 귀속 규칙 유지, 원시 평가 결과 보존이다. 발견률 개선 또는 비용 감소 중 하나를 실측으로 확인하고 나머지 지표의 악화를 함께 평가한다. 발견률 3%p 하락, 결과당 비용 15% 증가를 초기 조사 기준으로 제안하며 자동 합격/탈락선으로 고정하지 않는다. 샘플 수와 신뢰구간이 부족하면 확대 평가 후 결정한다. 이 수치는 측정값이 아니다.

우선 착수 범위는 P0와 P1이다. 커버리지 원장 재작성, 스킬 로더 교체, 무제한 병렬화, 외부 도구의 일괄 추가는 선정하지 않았다. 이미 있는 구현과 비용을 고려하면 후보의 보존과 검증 근거 개선이 먼저 검증할 가설이다.
