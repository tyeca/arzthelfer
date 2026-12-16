// Who holds the intro calls, in which languages. Must match BOOKING_HOSTS of
// the booking service (same ids and languages): deploy/docker-compose.nginx.yml.
// photo: file in static/img/ (square, ~192 px, no EXIF) or null for initials.
export default [
  { id: 'hanna', name: 'Hanna Bergen', photo: null, langs: ['de'] },
  { id: 'daniel', name: 'Daniel Che', photo: '/img/daniel-che.jpg', langs: ['ru', 'en'] },
]
