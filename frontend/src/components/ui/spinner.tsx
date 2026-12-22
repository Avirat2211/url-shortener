import { cn } from "cn"
import { Loader2Icon } from "lucide-react"

/** Decorative: pair it with text that says what is loading. */
function Spinner({ className, ...props }: React.ComponentProps<"svg">) {
  return (
    <Loader2Icon
      data-slot="spinner"
      aria-hidden
      className={cn("size-4 animate-spin", className)}
      {...props}
    />
  )
}

export { Spinner }
