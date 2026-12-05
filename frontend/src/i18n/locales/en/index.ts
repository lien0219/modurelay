import siteConcurrency from './siteConcurrency'
import adminAccessKeys from './adminAccessKeys'
import mcp from './mcp'
import landing from './landing'
import common from './common'
import dashboard from './dashboard'
import channelMonitorV2 from './channelMonitorV2'
import batchImage from './batchImage'
import admin from './admin'
import misc from './misc'
import activity from './activity'
import distribution from './distribution'
import canvas from './canvas'
import tools from './tools'
import invoices from './invoices'
import billingCenter from './billingCenter'
import tickets from './tickets'
import cryptoRecharge from './cryptoRecharge'
import publicSupport from './publicSupport'
import supportChat from './supportChat'

export default {
  siteConcurrency,
  adminAccessKeys,
  mcp,
  ...landing,
  ...common,
  ...dashboard,
  ...channelMonitorV2,
  ...batchImage,
  admin,
  ...misc,
  ...activity,
  ...distribution,
  ...canvas,
  ...tools,
  invoices,
  billingCenter,
  cryptoRecharge,
  publicSupport,
  supportChat,
  ...tickets,
  nav: {
    ...common.nav,
    ...tools.nav,
    ...tickets.nav,
  },
}
