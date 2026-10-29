import { createBrowserRouter } from 'react-router'
import { HomePage } from '@/pages/home'

export const routes = [{ path: '/', element: <HomePage /> }]

export const router = createBrowserRouter(routes)
