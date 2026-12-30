// Single axios module for the whole app. Views import this instead of 'axios'
// so connection settings and future interceptors live in one place. It re-exports
// the shared axios instance on purpose: existing axios.defaults calls in stores
// and the router must keep affecting every request.
import axios from 'axios';

axios.defaults.withCredentials = true;

export default axios;
