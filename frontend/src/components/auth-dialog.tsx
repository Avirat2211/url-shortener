import { type FormEvent, type ReactElement, useState } from "react";
import { logIn, signUp, type User } from "@/api";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Spinner } from "@/components/ui/spinner";

interface Props {
  /** The button that opens the dialog. Focus returns to it on close. */
  trigger: ReactElement;
  onSignedIn: (user: User) => void;
}

export function AuthDialog({ trigger, onSignedIn }: Props) {
  return (
    <Dialog>
      <DialogTrigger asChild>{trigger}</DialogTrigger>
      <DialogContent>
        {/* Mounted only while open, so it starts empty every time. */}
        <AuthForm onSignedIn={onSignedIn} />
      </DialogContent>
    </Dialog>
  );
}

function AuthForm({ onSignedIn }: Pick<Props, "onSignedIn">) {
  const [creating, setCreating] = useState(false);
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (loading) return;
    setError(null);
    setLoading(true);
    const response = await (creating ? signUp : logIn)(email, password);
    setLoading(false);
    if (response.ok) {
      onSignedIn(response.data.user);
    } else {
      setError(response.error);
    }
  };

  const action = creating ? "Create account" : "Sign in";
  return (
    <>
      <DialogTitle>{action}</DialogTitle>
      <DialogDescription>
        Links you shorten while signed in are kept in My links.
      </DialogDescription>
      <form onSubmit={handleSubmit} className="mt-6 grid gap-5">
        <div className="grid gap-2.5">
          <Label htmlFor="email">Email</Label>
          <Input
            id="email"
            type="email"
            autoComplete="username"
            required
            maxLength={254}
            className="h-12 font-sans"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
          />
        </div>
        <div className="grid gap-2.5">
          <Label htmlFor="password">Password</Label>
          <Input
            id="password"
            type="password"
            autoComplete={creating ? "new-password" : "current-password"}
            required
            minLength={creating ? 8 : undefined}
            maxLength={128}
            aria-describedby={creating ? "password-hint" : undefined}
            className="h-12 font-sans"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
          {creating && (
            <p id="password-hint" className="text-sm text-muted-foreground">
              At least 8 characters. There's no password reset yet, so keep it somewhere safe.
            </p>
          )}
        </div>
        {error && (
          <p role="alert" className="text-sm text-destructive">
            {error}
          </p>
        )}
        <Button type="submit" disabled={loading} className="h-12 text-base">
          {loading && <Spinner />}
          {action}
        </Button>
      </form>
      <p className="mt-5 text-sm text-muted-foreground">
        {creating ? "Already have an account?" : "No account yet?"}{" "}
        <button
          type="button"
          onClick={() => {
            setCreating(!creating);
            setError(null);
          }}
          className="cursor-pointer rounded-sm font-medium text-foreground underline underline-offset-4 focus-visible:outline-2 focus-visible:outline-offset-2"
        >
          {creating ? "Sign in" : "Create one"}
        </button>
      </p>
    </>
  );
}
