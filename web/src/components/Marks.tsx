function Cloud({ className, viewBox }: { className: string; viewBox: string }) {
  return (
    <svg className={className} viewBox={viewBox} fill="currentColor" aria-hidden="true">
      <circle cx="6.5" cy="14" r="4.5" />
      <circle cx="11.25" cy="10.25" r="5.75" />
      <circle cx="16" cy="14" r="4.5" />
      <rect x="6.5" y="14" width="9.5" height="4.5" />
    </svg>
  )
}

export function BrandMark() {
  return <Cloud className="brand-mark" viewBox="1.5 4 19.5 15" />
}

export function EmptyGraphObject() {
  return <Cloud className="empty-object" viewBox="1.5 4 19.5 15" />
}
