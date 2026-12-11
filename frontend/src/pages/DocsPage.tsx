import { ExternalLink } from "lucide-react"
import { Link } from "@tanstack/react-router"
import { API_URL } from "../api"
import { Button } from "@/components/ui/button"
import { Logo } from "@/components/Logo"

export default function DocsPage() {
  return (
    <main id="main-content" className="mx-auto min-h-dvh w-full max-w-6xl px-4 py-4 sm:px-6 sm:py-8">
      <header className="flex items-center justify-between gap-3">
        <Link to="/" className="inline-flex min-h-11 items-center"><Logo /></Link>
        <Button className="min-h-11" render={<a href={`${API_URL}/docs`} target="_blank" rel="noreferrer" />}>
          Open full API reference <ExternalLink data-icon="inline-end" />
        </Button>
      </header>
      <div className="mt-6 mb-6">
        <h1 className="text-3xl font-semibold tracking-tight">PayUp API reference</h1>
        <p className="mt-1 text-muted-foreground">Interactive endpoint documentation. Group and account operations require a signed-in session.</p>
      </div>
      <iframe
        title="Interactive PayUp API reference"
        src={`${API_URL}/docs`}
        loading="lazy"
        className="min-h-[75dvh] w-full rounded-2xl border border-border bg-background"
      />
    </main>
  )
}
