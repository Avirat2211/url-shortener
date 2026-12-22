import { toast } from "sonner";

export async function copyLink(url: string) {
  try {
    await navigator.clipboard.writeText(url);
    toast.success("Short link copied");
  } catch {
    toast.error("Couldn't copy. Select the link and copy it manually.");
  }
}
