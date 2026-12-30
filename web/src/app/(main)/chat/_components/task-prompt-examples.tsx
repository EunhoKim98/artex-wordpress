"use client";

import { useState } from "react";

import { ListChecksIcon } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";

const examples = [
  {
    title: "대상 선정부터 점검",
    prompt:
      "WordPress 플러그인 버그바운티 연구 태스크를 만들어줘. 현재 Wordfence Resourceful Researcher 정책에 맞는 플러그인 후보를 선정하고, 최신 버전·설치 수·제외 대상을 확인해줘. 허용된 취약점 유형과 공격자 권한으로 범위를 정한 뒤, 소유한 WordPress 테스트베드에서만 검증해줘. 발견한 후보는 재현 절차와 HTTP 증거를 남기고, 외부 제출은 하지 마.",
  },
  {
    title: "특정 플러그인 점검",
    prompt:
      "[플러그인 슬러그] 점검 태스크를 만들어줘. 현재 Wordfence Resourceful Researcher 정책상 적격한지 먼저 확인하고, 통과하면 최신 배포 버전을 소유한 WordPress 테스트베드에 설치해줘. 허용된 취약점 유형·최소 공격자 권한 안에서 소스 분석과 재현을 진행하고, 증거와 반증을 정리해줘. 조건에 맞지 않으면 보류 이유를 알려줘. 외부 사이트 점검과 외부 제출은 하지 마.",
  },
];

export function TaskPromptExamples({
  onPick,
  disabled = false,
  compact = false,
}: {
  onPick: (prompt: string) => void;
  disabled?: boolean;
  compact?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const content = (
    <div lang="ko" className="space-y-3 text-start">
      <div>
        <p className="font-medium text-sm">태스크 생성 예시</p>
        <p className="mt-1 text-muted-foreground text-xs">
          선택하면 입력창에 추가됩니다. 대괄호 내용을 바꾸고 검토한 뒤 전송하세요.
        </p>
      </div>
      <div className={compact ? "grid gap-2" : "grid gap-3 md:grid-cols-2"}>
        {examples.map((example) => (
          <button
            key={example.title}
            type="button"
            disabled={disabled}
            className="rounded-xl border bg-card p-4 text-start transition-colors hover:bg-muted/60 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-not-allowed disabled:opacity-50"
            aria-label={`${example.title} 예시를 입력창에 추가`}
            onClick={() => {
              onPick(example.prompt);
              setOpen(false);
            }}
          >
            <span className="mb-2 block font-medium text-sm">{example.title}</span>
            <span className="block text-muted-foreground text-xs leading-relaxed">{example.prompt}</span>
          </button>
        ))}
      </div>
    </div>
  );

  if (!compact) return content;
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button type="button" variant="ghost" size="sm" disabled={disabled} className="mb-2" lang="ko">
          <ListChecksIcon className="size-4" />
          태스크 예시
        </Button>
      </PopoverTrigger>
      <PopoverContent align="start" className="max-h-[65vh] w-[min(32rem,calc(100vw-2rem))] overflow-y-auto">
        {content}
      </PopoverContent>
    </Popover>
  );
}
