import { useId, type ComponentProps, type ReactNode } from "react";

export function TextField({
  label,
  errorMessage,
  hint,
  ...inputProps
}: { label: string; errorMessage?: string; hint?: string } & ComponentProps<"input">) {
  const inputId = useId();
  const messageId = `${inputId}-message`;
  return (
    <div>
      <label htmlFor={inputId} className="mb-1 block text-sm font-medium">
        {label}
      </label>
      <input
        id={inputId}
        aria-invalid={errorMessage ? true : undefined}
        aria-describedby={errorMessage || hint ? messageId : undefined}
        className="w-full rounded-xl border border-line bg-surface px-3 py-2.5 text-ink"
        {...inputProps}
      />
      {(errorMessage || hint) && (
        <p id={messageId} className={`mt-1 text-sm ${errorMessage ? "text-danger" : "text-muted"}`}>
          {errorMessage ?? hint}
        </p>
      )}
    </div>
  );
}

export function PrimaryButton(props: ComponentProps<"button">) {
  return (
    <button
      {...props}
      className={`rounded-full bg-accent px-5 py-2.5 font-semibold text-on-accent disabled:opacity-60 ${props.className ?? ""}`}
    />
  );
}

export function SecondaryButton(props: ComponentProps<"button">) {
  return (
    <button
      {...props}
      className={`rounded-full border border-line px-5 py-2.5 text-ink hover:bg-surface disabled:opacity-60 ${props.className ?? ""}`}
    />
  );
}

export function Alert({ children }: { children: ReactNode }) {
  return (
    <div role="alert" className="rounded-xl border border-danger px-4 py-3 text-sm text-danger">
      {children}
    </div>
  );
}
