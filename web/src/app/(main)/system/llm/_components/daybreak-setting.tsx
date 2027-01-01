"use client";

import { toast } from "sonner";

import { Label } from "@/components/ui/label";
import { daybreakValue, withDaybreak } from "@/lib/daybreak";

export function DaybreakSetting({ extraBody, onChange }: { extraBody: string; onChange: (value: string) => void }) {
  return (
    <div className="grid gap-2">
      <Label htmlFor="p-daybreak">Daybreak 접근 등급</Label>
      <select
        id="p-daybreak"
        className="h-10 w-full rounded-md border bg-background px-3 text-sm"
        value={daybreakValue(extraBody)}
        onChange={(event) => {
          try {
            onChange(withDaybreak(extraBody, event.target.value));
          } catch (error) {
            toast.error(error instanceof Error ? error.message : "추가 설정을 확인하세요");
          }
        }}
      >
        <option value="">계정 기본값 (요청값 생략)</option>
        <option value="standard">Standard</option>
        <option value="daybreak_blue">Daybreak Blue</option>
        <option value="daybreak_red">Daybreak Red</option>
      </select>
      <p className="text-muted-foreground text-xs">
        승인받은 등급을 선택하고 연결 테스트에서 실제 적용 등급을 확인하세요. 선택만으로 계정 권한이 부여되지는
        않습니다. 개인 ChatGPT 승인과 API 프로젝트 승인은 별개입니다.
      </p>
      <p className="text-muted-foreground text-xs">
        Blue는 gpt-6-sol 등 지원 모델이 필요합니다. gpt-6.1-sol 등 일부 모델은 Red 승인이 필요합니다.{" "}
        <a
          className="underline"
          href="https://developers.openai.com/api/docs/guides/daybreak"
          target="_blank"
          rel="noreferrer"
        >
          모델별 공식 적용 기준
        </a>
      </p>
    </div>
  );
}
