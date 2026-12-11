import { ExternalLink } from "lucide-react"
import { API_URL } from "../api"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"

export default function DocsPage() {
  return (
    <main id="main-content" className="mx-auto min-h-dvh w-full max-w-6xl px-4 py-6 sm:px-6 sm:py-10">
      <Card className="mb-4">
        <CardHeader>
          <CardTitle>PayUp API reference</CardTitle>
          <CardDescription>Interactive endpoint documentation. Group and account operations require a signed-in session.</CardDescription>
        </CardHeader>
        <CardContent>
          <Button render={<a href={`${API_URL}/docs`} target="_blank" rel="noreferrer" />}>
            Open full API reference <ExternalLink data-icon="inline-end" />
          </Button>
        </CardContent>
      </Card>
      <iframe
        title="Interactive PayUp API reference"
        src={`${API_URL}/docs`}
        loading="lazy"
        className="min-h-[75dvh] w-full rounded-xl border border-border bg-background"
      />
    </main>
  )
}
