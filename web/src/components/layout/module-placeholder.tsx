import Link from "next/link";
import { ArrowUpRight, Layers } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";

interface ModulePlaceholderProps {
  title: string;
  question: string;
  endpoint: string;
  issue: string;
}

export function ModulePlaceholder({
  title,
  question,
  endpoint,
  issue,
}: ModulePlaceholderProps) {
  return (
    <Card className="max-w-2xl">
      <CardHeader className="border-b border-border-default pb-3">
        <div className="flex items-center gap-2">
          <Layers size={15} strokeWidth={1.5} className="text-action" />
          <CardTitle>{title}</CardTitle>
        </div>
        <Badge variant="action">{issue}</Badge>
      </CardHeader>
      <CardContent className="flex flex-col gap-3 pt-4">
        <p className="text-[13px] text-text-primary">{question}</p>
        <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
          <span className="font-mono-num text-[11px] text-text-muted">
            API: {endpoint}
          </span>
          <Link href="/styleguide/">
            <Button variant="outline" size="sm">
              Ver Styleguide
              <ArrowUpRight size={13} strokeWidth={1.5} />
            </Button>
          </Link>
        </div>
      </CardContent>
    </Card>
  );
}
