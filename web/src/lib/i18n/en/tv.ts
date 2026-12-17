import type { Shape } from '../types';
import type tr from '../tr/tv';

export default {
  open: 'TV screen',
  openTitle: 'Full-screen, self-updating status board without the sidebar',
  allOk: 'All monitors are up',
  nDown: '{n} monitors down',
  nPending: '{n} monitors being checked',
  counts: {
    up: 'Up',
    down: 'Down',
    pending: 'Pending',
    maintenance: 'Maintenance',
    paused: 'Paused',
  },
  since: '{d} ago',
  servers: '{n} servers with problems',
  fullscreen: 'Full screen',
  exit: 'Back to panel',
  offline: 'Live connection lost, data may be stale',
  empty: 'No monitors to show',
  tagFilter: 'Tag: {name}',
} satisfies Shape<typeof tr>;
