import { useId } from 'react';

/** The one mark for "a new version is there": a solid round badge with an up arrow cut out of it, in the current colour. */
export function UpdateMark({ size = 14, className = '' }: { size?: number; className?: string }) {
  const id = useId();
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" aria-hidden="true" className={`shrink-0 ${className}`}>
      <mask id={id}>
        <rect width="24" height="24" fill="white" />
        <path
          d="M12 17V7M7.5 11.5 12 7l4.5 4.5"
          stroke="black"
          strokeWidth="2.5"
          strokeLinecap="round"
          strokeLinejoin="round"
          fill="none"
        />
      </mask>
      <circle cx="12" cy="12" r="11" fill="currentColor" mask={`url(#${id})`} />
    </svg>
  );
}
