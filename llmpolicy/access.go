package llmpolicy

import (
	"regexp"
	"strings"
)

var accessPolicyCode = regexp.MustCompile(`\b(cyber_policy|access_program_not_enabled|unsupported_access_program|invalid_access_program)\b`)

// IsAccessPolicyError also recognizes the Responses SSE error message, where
// the SDK can discard the HTTP status and structured error code. These are
// deterministic policy/access rejections, not network outages or quota errors.
func IsAccessPolicyError(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return accessPolicyCode.MatchString(message) || strings.Contains(message, "this content was flagged for possible cybersecurity risk")
}

const AccessPolicyHint = "제공자의 사이버 정책 또는 접근 권한 검사에서 요청이 차단되었습니다. 자동 재시도나 대체 모델 전환 없이 요청을 중단했습니다. [LLM 설정](/system/llm/)에서 해당 프로필의 연결 테스트를 실행해 요청 등급과 실제 적용 등급을 확인하세요. 연결 성공이나 Blue 선택만으로 Daybreak 적용 또는 모든 요청의 허용이 보장되지는 않습니다. 실제 등급이 standard이면 승인된 계정·워크스페이스와 OAuth 연결 경로를 확인해야 합니다."

func ExplainAccessPolicyError(err error) string {
	if err == nil {
		return ""
	}
	if !IsAccessPolicyError(err) {
		return err.Error()
	}
	return "**provider_policy_block · 제공자 정책 차단**\n\n" + AccessPolicyHint + "\n\n원문 오류: " + err.Error()
}
