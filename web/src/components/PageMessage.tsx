export function PageMessage({ title, text }: { title: string; text?: string }) {
  return (
    <div className="mx-auto max-w-md px-4 py-16 text-center">
      <h1 className="text-2xl font-bold">{title}</h1>
      {text && <p className="mt-2 text-muted">{text}</p>}
    </div>
  );
}
