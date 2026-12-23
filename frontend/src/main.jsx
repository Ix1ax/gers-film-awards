import { createRoot } from 'react-dom/client'
import { Panel } from './features/panel/Panel'
import VotingPage from './features/voting/VotingPage'
import './styles/styles.css'

const panel = location.pathname.replace(/\/$/, '') === '/panel'
createRoot(document.getElementById('root')).render(panel ? <Panel /> : <VotingPage />)
