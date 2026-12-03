import * as React from "react";
import * as SwitchPrimitives from "@radix-ui/react-switch";
import { cn } from "@/lib/utils";

/** shadcn-ui Switch：on 时 button-primary 黑，off 时灰 */
const Switch = React.forwardRef<
  React.ElementRef<typeof SwitchPrimitives.Root>,
  React.ComponentPropsWithoutRef<typeof SwitchPrimitives.Root>
>(({ className, ...props }, ref) => (
  <SwitchPrimitives.Root
    className={cn(
      "peer inline-flex h-5 w-9 shrink-0 cursor-pointer items-center rounded-full border-2 border-transparent transition-colors",
      // 同 checkbox:视觉尺寸不动,手机端把热区撑到 44px 高
      "relative before:absolute before:left-1/2 before:top-1/2 before:-translate-x-1/2 before:-translate-y-1/2 before:h-11 before:w-full before:min-w-[44px] before:content-[''] sm:before:hidden",
      "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background",
      "disabled:cursor-not-allowed disabled:opacity-50",
      // 关闭态用更深的灰:以前 bg-muted / bg-input 与滑块、面板几乎同色(对比度约 1.0~1.4),开关本身看不出来。
      // #7f8a9e 在白底 3.5:1、浅灰面板 3.2:1;暗色 #6b7891 在深色底 ≥3.3:1(非文字控件要求 3:1)
      "data-[state=checked]:bg-button-primary data-[state=unchecked]:bg-[#7f8a9e] dark:data-[state=unchecked]:bg-[#6b7891]",
      className
    )}
    {...props}
    ref={ref}
  >
    <SwitchPrimitives.Thumb
      className={cn(
        "pointer-events-none block h-4 w-4 rounded-full bg-background shadow-sm ring-1 ring-black/5 transition-transform",
        "data-[state=checked]:translate-x-4 data-[state=unchecked]:translate-x-0"
      )}
    />
  </SwitchPrimitives.Root>
));
Switch.displayName = SwitchPrimitives.Root.displayName;

export { Switch };
