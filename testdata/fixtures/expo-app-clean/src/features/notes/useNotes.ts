import { useQuery } from '@tanstack/react-query';

import { fetchNotes } from './api';

export function useNotes() {
  return useQuery({ queryKey: ['notes'], queryFn: ({ signal }) => fetchNotes(signal) });
}
